//go:build integration

package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/liveness"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/platform/db"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func apiTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		container, err := postgres.Run(ctx, "postgres:17-alpine",
			postgres.WithDatabase("postgres"), postgres.WithUsername("postgres"), postgres.WithPassword("postgres"),
			testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)))
		if container != nil {
			t.Cleanup(func() {
				if err := testcontainers.TerminateContainer(container); err != nil {
					t.Error("terminate test container failed")
				}
			})
		}
		if err != nil {
			t.Fatal("start PostgreSQL test container failed")
		}
		dsn, err = container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			t.Fatal("construct test container connection failed")
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid PostgreSQL test admin configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, cfg.ConnConfig)
	if err != nil {
		t.Fatal("connect to PostgreSQL test admin failed")
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	var entropy [12]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		t.Fatal("generate disposable database name")
	}
	cfg.ConnConfig.Database = "envirohub_api_" + hex.EncodeToString(entropy[:])
	dbName := pgx.Identifier{cfg.ConnConfig.Database}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+dbName); err != nil {
		t.Fatal("create disposable API database failed")
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+dbName+" WITH (FORCE)"); err != nil {
			t.Error("drop disposable API database failed")
		}
	})
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("open disposable API test pool failed")
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	if err := db.Migrate(ctx, sqlDB, "up", io.Discard); err != nil {
		t.Fatal("migrate disposable API database failed")
	}
	return pool
}

func getJSON[T any](t *testing.T, handler http.Handler, target string) T {
	t.Helper()
	res := request(handler, target, "Bearer "+testToken)
	if res.Code != http.StatusOK {
		t.Fatalf("GET %s returned %d: %s", target, res.Code, res.Body)
	}
	var payload T
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestSeededAPI(t *testing.T) {
	pool := apiTestDB(t)
	s := store.New(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, id := range []string{"node-c", "node-a", "node-b"} {
		if err := s.AddNode(ctx, id, "", "", 60); err != nil {
			t.Fatal("seed device failed")
		}
	}
	metrics, err := registry.LoadMetrics()
	if err != nil {
		t.Fatal(err)
	}
	handler := New(testToken, s, metrics, pool.Ping, func() bool { return true })
	fresh := time.Now().UTC().Truncate(time.Second).Add(-time.Second)
	seed := func(id string, sequence int64, at time.Time, timeQuality string, measured *time.Time, readings ...store.Measurement) {
		t.Helper()
		_, err := s.Ingest(ctx, store.Telemetry{
			NodeID: id, BootID: "test-boot", BootCounter: 1, Sequence: sequence, ReceivedAt: at,
			MeasuredAt: measured, TimeQuality: timeQuality, Measurements: readings,
		})
		if err != nil {
			t.Fatal("seed telemetry failed")
		}
	}
	reading := func(sensor, metric string, value any, quality string) store.Measurement {
		return store.Measurement{SensorKey: sensor, DriverType: "unknown", MetricKey: metric, Quality: quality, Value: value}
	}
	seed("node-a", 1, fresh, "unsynced", nil,
		reading("temp", "temperature", 21.5, "good"))
	seed("node-a", 2, fresh.Add(time.Second), "synced", &fresh,
		reading("temp", "temperature", 23.5, "good"),
		reading("alpha", "temperature", nil, "sensor_error"))
	to := fresh.Add(2 * time.Second)
	seed("node-a", 3, to, "synced", &to, reading("temp", "temperature", 99.0, "good"))
	seed("node-c", 1, fresh, "unsynced", nil, reading("temp", "temperature", 1.0, "good"))

	const devices = "/api/v1/devices"
	const node = devices + "/node-a"
	detail := getJSON[struct {
		deviceSummary
		Sensors []sensorResponse `json:"sensors"`
	}](t, handler, node)
	if detail.Liveness.State != liveness.Online || len(detail.Sensors) != 2 || detail.Sensors[0].SensorID != "alpha" {
		t.Fatalf("unexpected device detail: %+v", detail)
	}

	type devicePage struct {
		Items []deviceSummary `json:"items"`
		Next  *string         `json:"next_cursor"`
	}
	page := getJSON[devicePage](t, handler, devices+"?status=online&limit=1")
	if len(page.Items) != 1 || page.Items[0].NodeID != "node-a" || page.Next == nil {
		t.Fatalf("unexpected first device page: %+v", page)
	}
	page = getJSON[devicePage](t, handler, devices+"?status=online&limit=1&cursor="+url.QueryEscape(*page.Next))
	if len(page.Items) != 1 || page.Items[0].NodeID != "node-c" || page.Next != nil {
		t.Fatalf("unexpected final device page: %+v", page)
	}

	latest := getJSON[struct {
		NodeID string       `json:"node_id"`
		Items  []latestItem `json:"items"`
	}](t, handler, node+"/latest")
	if latest.NodeID != "node-a" || len(latest.Items) != 2 || latest.Items[0].SensorID != "alpha" ||
		latest.Items[0].Value != nil || latest.Items[0].Quality != "sensor_error" ||
		latest.Items[1].Metric != "temperature" || latest.Items[1].Value != 99.0 ||
		latest.Items[1].Sequence != 3 || latest.Items[1].Unit != "Cel" {
		t.Fatalf("unexpected latest: %+v", latest)
	}
	type historyPage struct {
		From  time.Time     `json:"from"`
		To    time.Time     `json:"to"`
		Items []historyItem `json:"items"`
		Next  *string       `json:"next_cursor"`
	}
	baseHistory := node + "/history?metric=temperature&limit=1&from=" + fresh.Format(time.RFC3339Nano) + "&to=" + to.Format(time.RFC3339Nano)
	history := baseHistory
	for i, value := range []any{21.5, 23.5, nil} {
		page := getJSON[historyPage](t, handler, history)
		if !page.From.Equal(fresh) || !page.To.Equal(to) || len(page.Items) != 1 ||
			page.Items[0].Value != value || !page.Items[0].EffectiveAt.Equal(fresh) ||
			(page.Next != nil) != (i < 2) {
			t.Fatalf("unexpected history page %d: %+v", i, page)
		}
		if i == 0 && page.Items[0].MeasuredAt != nil {
			t.Fatal("unsynced history timestamp should be null")
		}
		if page.Next != nil {
			history = baseHistory + "&cursor=" + url.QueryEscape(*page.Next)
		}
	}
	empty := getJSON[historyPage](t, handler, node+"/history?metric=temperature&sensor_id=unknown")
	if empty.Items == nil || len(empty.Items) != 0 || empty.Next != nil || empty.To.Sub(empty.From) != 24*time.Hour {
		t.Fatalf("unexpected history for unknown sensor: %+v", empty)
	}
	fractional := fresh.Add(time.Nanosecond).Format(time.RFC3339Nano)
	history = node + "/history?metric=temperature&from=" + fresh.Format(time.RFC3339Nano) + "&to=" + fractional
	atTick := getJSON[historyPage](t, handler, history)
	if len(atTick.Items) != 3 {
		t.Fatalf("history ending just past a stored timestamp returned %d rows, want 3", len(atTick.Items))
	}
	history = node + "/history?metric=temperature&from=" + fractional + "&to=" + to.Format(time.RFC3339Nano)
	afterTick := getJSON[historyPage](t, handler, history)
	if len(afterTick.Items) != 0 {
		t.Fatalf("history starting just past a stored timestamp returned %d rows, want 0", len(afterTick.Items))
	}
}

func TestTask06REDStaleVersion(t *testing.T) {
	pool := apiTestDB(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "INSERT INTO nodes (node_id) VALUES ('node-a')"); err != nil {
		t.Fatal("provision test node failed")
	}
	metrics, err := registry.LoadMetrics()
	if err != nil {
		t.Fatal("load metrics failed")
	}
	handler := New(testToken, store.New(pool), metrics, pool.Ping, func() bool { return true })
	created := task06Request(handler, "POST", "/api/v1/alert-rules", "application/json", validRuleBody)
	location := created.Header().Get("Location")
	if created.Code != 201 || location == "" {
		t.Fatalf("create prerequisite returned HTTP %d, want 201 with Location", created.Code)
	}
	put := func(body string) int {
		return task06Request(handler, "PUT", location, "application/json", body).Code
	}
	if got := put(`{"version":1,` + validRuleBody[1:]); got != 200 {
		t.Fatalf("current version PUT returned HTTP %d", got)
	}
	staleBody := strings.Replace(validRuleBody, "Humidity", "Must not overwrite", 1)
	if got := put(`{"version":1,` + staleBody[1:]); got != 409 {
		t.Errorf("stale version PUT returned HTTP %d, want 409", got)
	}
	var persisted struct {
		Name    string
		Version int
	}
	res := task06Request(handler, "GET", location, "", "")
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &persisted) != nil ||
		persisted.Version != 2 || persisted.Name != "Humidity" {
		t.Error("stale PUT changed the rule")
	}
}
