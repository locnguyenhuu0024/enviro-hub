//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/platform/db"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

func task06API(t *testing.T) (*pgxpool.Pool, http.Handler) {
	t.Helper()
	pool := apiTestDB(t)
	if _, err := pool.Exec(context.Background(), "INSERT INTO nodes (node_id) VALUES ('node-a')"); err != nil {
		t.Fatal("provision test node failed")
	}
	metrics, err := registry.LoadMetrics()
	if err != nil {
		t.Fatal("load metrics failed")
	}
	return pool, New(testToken, store.New(pool), metrics, pool.Ping, func() bool { return true },
		SystemOptions{Version: "integration-version", TelegramConfigured: true})
}

func task06Event(t *testing.T, pool *pgxpool.Pool, ruleID int64, sensor string) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `INSERT INTO alert_events
 (rule_id, rule_snapshot, node_id, sensor_key, metric_key, unit, state, triggered_at, trigger_value, trigger_effective_at)
 VALUES ($1, '{"name":"Humidity"}', 'node-a', $2, 'humidity', '%RH', 'firing',
 '2026-12-17 12:00:00+00', 31, '2026-12-17 11:59:00+00') RETURNING id`, ruleID, sensor).Scan(&id)
	if err != nil {
		t.Fatal("seed firing alert failed")
	}
	return id
}

func decodeTask06[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal("decode task response failed")
	}
	return value
}

func TestTask06RulesAlertsAndTelegram(t *testing.T) {
	pool, handler := task06API(t)
	spec := loadOpenAPI(t)
	const rules = "/api/v1/alert-rules"
	const rulePath = rules + "/{rule_id}"
	const alerts = "/api/v1/alerts"
	const alertPath = alerts + "/{id}"
	const telegram = "/api/v1/notifications/telegram/test"
	const mimeJSON = "application/json"
	call := func(method, path, target, body string, status int) []byte {
		t.Helper()
		res := task06Request(handler, method, target, mimeJSON, body)
		assertOpenAPIResponse(t, spec, method, path, status, res)
		return res.Body.Bytes()
	}
	seed := decodeTask06[struct{ Items []store.AlertRule }](t, call("GET", rules, rules+"?node_id=drybox-001", "", 200))
	if len(seed.Items) != 1 {
		t.Fatal("expected one seeded rule")
	}
	r := seed.Items[0]
	if r.SensorID == nil || *r.SensorID != "dht11" || r.Metric != "humidity" ||
		r.AlertCondition != (store.AlertCondition{Operator: "gt", Threshold: 30, DurationSec: 3600}) ||
		r.Recovery != (store.AlertCondition{Operator: "lt", Threshold: 28, DurationSec: 600}) ||
		r.CooldownSec != 600 || !r.NotifyTelegram || !r.Enabled {
		t.Fatal("seeded rule does not match D-008")
	}

	created := task06Request(handler, "POST", rules, mimeJSON, validRuleBody)
	assertOpenAPIResponse(t, spec, "POST", rules, 201, created)
	rule := decodeTask06[store.AlertRule](t, created.Body.Bytes())
	ruleURL := rules + "/" + strconv.FormatInt(rule.ID, 10)
	if created.Header().Get("Location") != ruleURL || rule.Version != 1 || rule.CooldownSec != 600 ||
		rule.States == nil || len(rule.States) != 0 || !rule.Enabled || !rule.NotifyTelegram {
		t.Fatal("incorrect rule defaults or Location")
	}
	if got := decodeTask06[store.AlertRule](t, call("GET", rulePath, ruleURL, "", 200)); !reflect.DeepEqual(got, rule) {
		t.Error("GET did not return the created rule")
	}
	firstID := task06Event(t, pool, rule.ID, "dht11")
	secondID := task06Event(t, pool, rule.ID, "sensor_b")
	firstURL := alerts + "/" + strconv.FormatInt(firstID, 10)
	secondURL := alerts + "/" + strconv.FormatInt(secondID, 10)
	const filters = "?state=firing&node_id=node-a&limit=1&from=2026-12-17T12:00:00Z&to=2026-12-17T12:00:01Z&rule_id="
	listURL := alerts + filters + strconv.FormatInt(rule.ID, 10)
	type page struct {
		Items      []store.AlertEvent
		NextCursor *string `json:"next_cursor"`
	}
	first := decodeTask06[page](t, call("GET", alerts, listURL, "", 200))
	if len(first.Items) != 1 || first.Items[0].ID != secondID || first.NextCursor == nil {
		t.Fatal("first page did not sort timestamp ties by descending ID")
	}
	last := decodeTask06[page](t, call("GET", alerts, listURL+"&cursor="+url.QueryEscape(*first.NextCursor), "", 200))
	if len(last.Items) != 1 || last.Items[0].ID != firstID || last.NextCursor != nil {
		t.Error("cursor did not continue after the last tuple")
	}
	empty := decodeTask06[page](t, call("GET", alerts, alerts+"?to=2026-12-17T12:00:00Z", "", 200))
	if len(empty.Items) != 0 {
		t.Error("upper time bound included an event at the boundary")
	}

	ack := call("POST", alertPath+"/ack", firstURL+"/ack", "", 200)
	acked := decodeTask06[store.AlertEvent](t, ack)
	if acked.AcknowledgedAt == nil || acked.Revision != 2 || acked.State != "firing" {
		t.Error("ack did not preserve firing state and record one revision")
	}
	if repeated := call("POST", alertPath+"/ack", firstURL+"/ack", "", 200); string(ack) != string(repeated) {
		t.Error("repeat ack changed the event")
	}
	disabled := decodeTask06[store.AlertRule](t,
		call("PUT", rulePath, ruleURL, `{"version":1,"enabled":false,`+validRuleBody[1:], 200))
	if disabled.Enabled || disabled.Version != 2 {
		t.Error("disable did not update the rule")
	}
	resolved := call("GET", alertPath, secondURL, "", 200)
	resolvedEvent := decodeTask06[store.AlertEvent](t, resolved)
	if resolvedEvent.State != "resolved" || resolvedEvent.Resolution == nil || *resolvedEvent.Resolution != "rule_disabled" ||
		resolvedEvent.ResolvedAt == nil || resolvedEvent.Revision != 2 {
		t.Error("disable did not resolve the firing event")
	}
	resolvedFields := decodeTask06[map[string]any](t, resolved)
	delete(resolvedFields, "deliveries")
	got := call("POST", alertPath+"/ack", secondURL+"/ack", "", 200)
	if !reflect.DeepEqual(decodeTask06[map[string]any](t, got), resolvedFields) {
		t.Error("ack changed a resolved event")
	}
	call("PUT", rulePath, ruleURL, `{"version":2,`+validRuleBody[1:], 200)
	deletedID := task06Event(t, pool, rule.ID, "dht11")
	call("DELETE", rulePath, ruleURL, "", 204)
	call("GET", rulePath, ruleURL, "", 404)
	deleted := decodeTask06[store.AlertEvent](t,
		call("GET", alertPath, alerts+"/"+strconv.FormatInt(deletedID, 10), "", 200))
	if deleted.State != "resolved" || deleted.RuleID != nil || deleted.Resolution == nil || *deleted.Resolution != "rule_deleted" ||
		deleted.Revision != 2 || len(deleted.RuleSnapshot) == 0 {
		t.Error("delete did not preserve resolved event history")
	}
	call("GET", "/api/v1/metrics", "/api/v1/metrics", "", 200)
	system := decodeTask06[struct {
		Version            string
		TelegramConfigured bool `json:"telegram_configured"`
	}](t, call("GET", "/api/v1/system", "/api/v1/system", "", 200))
	if system.Version != "integration-version" || !system.TelegramConfigured {
		t.Error("system settings were not returned")
	}
	call("POST", telegram, telegram, "", 202)
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM notification_deliveries
 WHERE alert_event_id IS NULL AND kind='test' AND status='pending' AND channel='telegram' AND attempts=0`).Scan(&count); err != nil || count != 1 {
		t.Error("test endpoint did not insert a pending delivery")
	}
}

func TestTask06Series(t *testing.T) {
	pool, handler := task06API(t)
	spec := loadOpenAPI(t)
	ctx := context.Background()
	s := store.New(pool)
	start := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	for i, sample := range []struct {
		delta        time.Duration
		key, quality string
		value        any
	}{
		{-time.Second, "dht11", "good", 90.0},
		{0, "dht11", "good", 20.0},
		{time.Minute, "dht11", "out_of_range", 32.0},
		{2 * time.Minute, "dht11", "sensor_error", nil},
		{2 * time.Minute, "other", "good", 100.0},
		{5 * time.Minute, "dht11", "sensor_error", nil},
		{15 * time.Minute, "dht11", "good", 90.0},
	} {
		msg := store.Telemetry{NodeID: "node-a", BootID: "11111111-1111-4111-8111-111111111111",
			BootCounter: 1, Sequence: int64(i + 1), TimeQuality: "unsynced", ReceivedAt: start.Add(sample.delta),
			Measurements: []store.Measurement{{SensorKey: sample.key, DriverType: "dht11", MetricKey: "humidity",
				Quality: sample.quality, Value: sample.value}}}
		if _, err := s.Ingest(ctx, msg); err != nil {
			t.Fatal("seed series measurement failed")
		}
	}
	const path = "/api/v1/devices/{id}/series"
	const base = "/api/v1/devices/node-a/series?metric=humidity&bucket_sec=300&"
	const bounds = "&from=2026-12-17T12:00:00Z&to=2026-12-17T12:15:00Z"
	res := task06Request(handler, "GET", base+"sensor_id=dht11"+bounds, "", "")
	assertOpenAPIResponse(t, spec, "GET", path, 200, res)
	got := decodeTask06[seriesResponse](t, res.Body.Bytes())
	if got.SensorID != "dht11" || !got.From.Equal(start) || !got.To.Equal(start.Add(15*time.Minute)) || len(got.Items) != 2 {
		t.Fatal("incorrect series range or bucket count")
	}
	a, b := got.Items[0], got.Items[1]
	if !a.BucketStart.Equal(start) || a.Count != 2 || a.ErrorCount != 1 ||
		a.Min == nil || *a.Min != 20 || a.Max == nil || *a.Max != 32 || a.Avg == nil || *a.Avg != 26 {
		t.Error("incorrect first bucket aggregates")
	}
	if !b.BucketStart.Equal(start.Add(5*time.Minute)) || b.Count != 0 || b.ErrorCount != 1 ||
		b.Min != nil || b.Max != nil || b.Avg != nil {
		t.Error("incorrect sensor-error-only bucket")
	}
	unknown := task06Request(handler, "GET", base+"sensor_id=unknown-sensor&to=2026-12-17T12:15:00Z", "", "")
	assertOpenAPIResponse(t, spec, "GET", path, 200, unknown)
	empty := decodeTask06[seriesResponse](t, unknown.Body.Bytes())
	if empty.Items == nil || len(empty.Items) != 0 || empty.SensorID != "unknown-sensor" || empty.To.Sub(empty.From) != 24*time.Hour {
		t.Error("unknown sensor or history-compatible default range is incorrect")
	}
}

func TestTask06MigrationRollback(t *testing.T) {
	pool := apiTestDB(t)
	ctx := context.Background()
	conn := stdlib.OpenDBFromPool(pool)
	defer conn.Close()
	var count int
	const seed = "SELECT count(*) FROM alert_rules WHERE seed_key='drybox-001-dht11-humidity'"
	if err := pool.QueryRow(ctx, seed).Scan(&count); err != nil || count != 1 {
		t.Fatal("expected one default rule after migrate up")
	}
	if err := db.Migrate(ctx, conn, "down", io.Discard); err != nil {
		t.Fatal("reverse seed migration failed")
	}
	if err := pool.QueryRow(ctx, seed).Scan(&count); err != nil || count != 0 {
		t.Fatal("seed remains after down migration")
	}
	if err := db.Migrate(ctx, conn, "down", io.Discard); err != nil {
		t.Fatal("reverse alerts migration failed")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema='public'
 AND table_name IN ('alert_rules','alert_states','alert_events','notification_deliveries')`).Scan(&count); err != nil || count != 0 {
		t.Fatal("alert tables remain after down migration")
	}
	if err := db.Migrate(ctx, conn, "up", io.Discard); err != nil {
		t.Fatal("reapply alert migrations failed")
	}
	if err := pool.QueryRow(ctx, seed).Scan(&count); err != nil || count != 1 {
		t.Fatal("expected one default rule after reapplying migrations")
	}
}

func TestTask06RuleCap(t *testing.T) {
	pool, handler := task06API(t)
	_, err := pool.Exec(context.Background(), `INSERT INTO alert_rules
 (name, node_id, metric_type_id, operator, threshold, duration_sec, recovery_operator, recovery_threshold, recovery_duration_sec)
 SELECT 'capacity fixture', 'node-a', (SELECT id FROM metric_types WHERE key='humidity'), 'gt', 30, 1, 'lt', 28, 1
 FROM generate_series(1, 198)`)
	if err != nil {
		t.Fatal("populate alert rule capacity fixture failed")
	}
	status := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			status <- task06Request(handler, "POST", "/api/v1/alert-rules", "application/json", validRuleBody).Code
		}()
	}
	codes := map[int]int{}
	codes[<-status]++
	codes[<-status]++
	if codes[201] != 1 || codes[409] != 1 {
		t.Fatalf("concurrent create statuses = %v, want one 201 and one 409", codes)
	}
}
