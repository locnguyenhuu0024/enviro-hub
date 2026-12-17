//go:build integration

package store_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/ingest"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/platform/db"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
	"github.com/locnguyenhuu0024/enviro-hub/protocol"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func setup(t *testing.T) (context.Context, *pgxpool.Pool, *store.Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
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
		url, err = container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			t.Fatal("construct test container connection failed")
		}
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("invalid PostgreSQL test admin configuration")
	}
	admin, err := pgx.ConnectConfig(ctx, cfg.ConnConfig)
	if err != nil {
		t.Fatal("connect to PostgreSQL test admin failed")
	}
	t.Cleanup(func() { admin.Close(context.Background()) })

	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := "envirohub_t_" + hex.EncodeToString(random[:])
	identifier := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		t.Fatal("create disposable database failed")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+identifier+" WITH (FORCE)"); err != nil {
			t.Error("drop disposable database failed")
		}
	})
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("open disposable test pool failed")
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { sqlDB.Close() })
	if err := db.Migrate(ctx, sqlDB, "up", io.Discard); err != nil {
		t.Fatal("migrate test database failed")
	}
	if _, err := pool.Exec(ctx, "INSERT INTO nodes(node_id) VALUES ('node-a')"); err != nil {
		t.Fatal(err)
	}
	return ctx, pool, store.New(pool)
}

func sample(boot string, counter, sequence int64) store.Telemetry {
	return store.Telemetry{NodeID: "node-a", BootID: boot, BootCounter: counter, Sequence: sequence,
		TimeQuality: "unsynced", ReceivedAt: time.Now().UTC(),
		Measurements: []store.Measurement{{SensorKey: "temp", DriverType: "unknown", MetricKey: "temperature", Quality: "good", Value: 21.5}},
	}
}

func put(t *testing.T, ctx context.Context, s *store.Store, msg store.Telemetry) store.IngestResult {
	t.Helper()
	result, err := s.Ingest(ctx, msg)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func assertCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string, want int) {
	t.Helper()
	var got int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("%s count=%d, want %d", table, got, want)
	}
}

func assertLatest(t *testing.T, ctx context.Context, pool *pgxpool.Pool, boot string, counter, sequence int64) {
	t.Helper()
	var b string
	var c, s int64
	if err := pool.QueryRow(ctx, "SELECT boot_id, boot_counter, sequence FROM latest_measurements").Scan(&b, &c, &s); err != nil {
		t.Fatal(err)
	}
	if b != boot || c != counter || s != sequence {
		t.Errorf("latest=(%q,%d,%d), want (%q,%d,%d)", b, c, s, boot, counter, sequence)
	}
}

func TestDuplicateMessage(t *testing.T) {
	ctx, pool, s := setup(t)
	msg := sample("bootA", 3, 10)
	put(t, ctx, s, msg)
	if _, err := s.Ingest(ctx, msg); err != store.ErrDuplicate {
		t.Errorf("duplicate error=%v, want ErrDuplicate", err)
	}
	assertCount(t, ctx, pool, "telemetry_ingest_keys", 1)
	assertCount(t, ctx, pool, "measurements", 1)
	assertCount(t, ctx, pool, "latest_measurements", 1)
}

func TestOutOfOrderAndReboot(t *testing.T) {
	ctx, pool, s := setup(t)
	put(t, ctx, s, sample("bootA", 3, 10))
	put(t, ctx, s, sample("bootA", 3, 9))
	assertCount(t, ctx, pool, "measurements", 2)
	assertLatest(t, ctx, pool, "bootA", 3, 10)
	put(t, ctx, s, sample("bootB", 4, 0))
	assertLatest(t, ctx, pool, "bootB", 4, 0)
}

func TestRegression(t *testing.T) {
	ctx, pool, s := setup(t)
	put(t, ctx, s, sample("bootA", 1, 0))
	put(t, ctx, s, sample("bootB", 5, 10))
	if result := put(t, ctx, s, sample("bootC", 1, 0)); !result.Regression {
		t.Error("regression flag missing")
	}
	assertCount(t, ctx, pool, "measurements", 3)
	assertLatest(t, ctx, pool, "bootB", 5, 10)
	if err := s.ResetEpoch(ctx, "node-a"); err != nil {
		t.Fatal(err)
	}
	assertCount(t, ctx, pool, "latest_measurements", 0)
	assertCount(t, ctx, pool, "measurements", 3)
	var max *int64
	if err := pool.QueryRow(ctx, `SELECT max_boot_counter FROM nodes WHERE node_id='node-a'`).Scan(&max); err != nil || max != nil {
		t.Fatalf("reset max boot counter is %v, query error: %v", max, err)
	}
	if result := put(t, ctx, s, sample("bootC", 1, 1)); result.Regression {
		t.Error("unexpected regression after reset")
	}
	assertLatest(t, ctx, pool, "bootC", 1, 1)
}

func TestMetricSeed(t *testing.T) {
	ctx, pool, _ := setup(t)
	expected, err := protocol.MetricTypes()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT key,display_name,canonical_unit,data_type,min_value,max_value FROM metric_types ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := pgx.CollectRows(rows, pgx.RowToStructByPos[protocol.MetricType])
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("seeded registry differs from protocol registry: %+v", actual)
	}
}

func TestTelemetryTypedValues(t *testing.T) {
	ctx, pool, s := setup(t)
	h, stats := integrationHandler(t, s)
	apply(t, ctx, h, "telemetry", `{
  "schema_version":1,"node_id":"node-a","boot_id":"bootA","boot_counter":3.0,"sequence":1e1,
  "time_quality":"unsynced",
  "metrics":[
   {"sensor_id":"temp","type":"temperature","unit":"Cel","value":22.5,"quality":"good"},
   {"sensor_id":"pir","type":"motion","unit":"bool","value":false,"quality":"good"},
   {"sensor_id":"humidity","type":"humidity","unit":"%RH","value":null,"quality":"sensor_error"}
  ],
  "health":{"rssi":-43,"uptime_sec":12,"free_heap":4096,"ignored":123}
 }`)
	for _, table := range []string{"measurements", "latest_measurements"} {
		assertCount(t, ctx, pool, table, 6)
		var valid int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` m
   JOIN metric_types mt ON mt.id=m.metric_type_id JOIN sensors s ON s.id=m.sensor_id
   WHERE m.boot_id='bootA' AND m.boot_counter=3 AND m.sequence=10
    AND m.time_quality='unsynced' AND m.measured_at IS NULL AND m.effective_at=m.received_at
    AND m.value_text IS NULL AND (
     (mt.key='temperature' AND m.value_num=22.5 AND m.quality='good' AND s.driver_type='unknown') OR
     (mt.key='motion' AND m.value_bool=false AND m.quality='good') OR
     (mt.key='humidity' AND m.value_num IS NULL AND m.value_bool IS NULL AND m.quality='sensor_error') OR
     (s.sensor_key='_node' AND s.driver_type='firmware' AND m.quality='good' AND
      ((mt.key='rssi' AND m.value_num=-43) OR (mt.key='uptime' AND m.value_num=12) OR
       (mt.key='free_heap' AND m.value_num=4096))))`).Scan(&valid)
		if err != nil || valid != 6 {
			t.Errorf("%s has %d expected typed rows, error: %v", table, valid, err)
		}
	}
	if stats.Snapshot()["accepted"] != 1 {
		t.Errorf("counters: %v", stats.Snapshot())
	}
}

func TestSyncedTextStorage(t *testing.T) {
	ctx, pool, s := setup(t)
	// The protocol seed has no text metric, so exercise persistence with a test row.
	if _, err := pool.Exec(ctx, `INSERT INTO metric_types (key,display_name,canonical_unit,data_type)
  VALUES ('test_text','Test text','1','text')`); err != nil {
		t.Fatal(err)
	}
	msg := sample("bootA", 1, 1)
	timestamp := msg.ReceivedAt.Add(-time.Minute).Truncate(time.Microsecond)
	msg.MeasuredAt = &timestamp
	msg.TimeQuality = "synced"
	msg.Measurements[0].MetricKey = "test_text"
	msg.Measurements[0].Value = "sample"
	put(t, ctx, s, msg)
	for _, table := range []string{"measurements", "latest_measurements"} {
		var correct bool
		err := pool.QueryRow(ctx, `SELECT value_text='sample' AND value_num IS NULL AND value_bool IS NULL
   AND measured_at=$1 AND effective_at=$1 AND time_quality='synced' FROM `+table, timestamp).Scan(&correct)
		if err != nil || !correct {
			t.Errorf("%s incorrect synced text row: %v", table, err)
		}
	}
}

func TestAtomicRollbackAndRetry(t *testing.T) {
	ctx, pool, s := setup(t)
	h, stats := integrationHandler(t, s)
	if _, err := pool.Exec(ctx, `ALTER TABLE latest_measurements ADD CHECK (value_bool IS DISTINCT FROM true)`); err != nil {
		t.Fatal(err)
	}
	msg := `{"schema_version":1,"node_id":"node-a","boot_id":"bootA","boot_counter":1,"sequence":1,
  "time_quality":"unsynced","metrics":[
   {"sensor_id":"temp","type":"temperature","unit":"Cel","value":22.5,"quality":"good"},
   {"sensor_id":"pir","type":"motion","unit":"bool","value":true,"quality":"good"}
  ]}`
	if err := h.HandleMessage(ctx, "env/v1/nodes/node-a/telemetry", []byte(msg)); err == nil {
		t.Fatal("store failure did not propagate to the ack boundary")
	}
	for _, table := range []string{"telemetry_ingest_keys", "sensors", "measurements", "latest_measurements"} {
		assertCount(t, ctx, pool, table, 0)
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE latest_measurements DROP CONSTRAINT latest_measurements_value_bool_check`); err != nil {
		t.Fatal(err)
	}
	apply(t, ctx, h, "telemetry", msg)
	assertCount(t, ctx, pool, "measurements", 2)
	counters := stats.Snapshot()
	if counters["store_error"] != 1 || counters["accepted"] != 1 {
		t.Errorf("counters: %v", counters)
	}
}

func TestRegistryMessages(t *testing.T) {
	ctx, pool, s := setup(t)
	if err := s.AddNode(ctx, "node-b", "Node B", "prototype", 20); err != nil {
		t.Fatal(err)
	}
	if err := s.AddNode(ctx, "node-b", "", "", 60); err != store.ErrNodeExists {
		t.Errorf("second add: %v", err)
	}
	put(t, ctx, s, sample("bootA", 1, 0))
	h, stats := integrationHandler(t, s)
	apply(t, ctx, h, "metadata", `{"schema_version":1,"node_id":"node-a","boot_id":"bootB","boot_counter":2,
  "hardware":"device","firmware_version":"v1","capabilities":["telemetry"],"sample_interval_sec":30,
  "sensors":[{"id":"temp","driver":"dht","metrics":["temperature"]},{"id":"pir","driver":"hc","metrics":["motion"]}]}`)
	var correct bool
	err := pool.QueryRow(ctx, `SELECT hardware='device' AND firmware_version='v1'
  AND capabilities='["telemetry"]'::jsonb AND sample_interval_sec=30 AND current_boot_id='bootB' AND max_boot_counter=1
  FROM nodes WHERE node_id='node-a'`).Scan(&correct)
	if err != nil || !correct {
		t.Fatalf("metadata node update incorrect: %v", err)
	}
	err = pool.QueryRow(ctx, `SELECT driver_type='dht' FROM sensors WHERE sensor_key='temp'`).Scan(&correct)
	if err != nil || !correct {
		t.Fatalf("metadata sensor update incorrect: %v", err)
	}
	assertCount(t, ctx, pool, "sensors", 2)
	apply(t, ctx, h, "heartbeat", `{"schema_version":1,"node_id":"node-a","boot_id":"bootC","boot_counter":3,"uptime_sec":0,"time_quality":"unsynced"}`)
	var seen time.Time
	err = pool.QueryRow(ctx, `SELECT last_seen_at,current_boot_id='bootC' FROM nodes WHERE node_id='node-a'`).Scan(&seen, &correct)
	if err != nil || !correct {
		t.Fatalf("heartbeat node update incorrect: %v", err)
	}
	apply(t, ctx, h, "status", `{"schema_version":1,"node_id":"node-a","state":"online"}`)
	err = pool.QueryRow(ctx, `SELECT last_seen_at=$1 AND last_status='online' AND last_status_at >= $1
  FROM nodes WHERE node_id='node-a'`, seen).Scan(&correct)
	if err != nil || !correct {
		t.Fatalf("status node update incorrect: %v", err)
	}
	if err := s.DisableNode(ctx, "node-a"); err != nil {
		t.Fatal(err)
	}
	apply(t, ctx, h, "status", `{"schema_version":1,"node_id":"node-a","state":"offline"}`)
	nodes, err := s.ListNodes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 || nodes[0].ID != "node-a" || nodes[0].Enabled || nodes[0].LastSeenAt == nil ||
		!nodes[0].LastSeenAt.Equal(seen) || nodes[1].ID != "node-b" || !nodes[1].Enabled || nodes[1].LastSeenAt != nil {
		t.Errorf("node listing incorrect: %+v", nodes)
	}
	err = pool.QueryRow(ctx, `SELECT last_status='online' FROM nodes WHERE node_id='node-a'`).Scan(&correct)
	if err != nil || !correct {
		t.Errorf("disabled status write: %v", err)
	}
	assertCount(t, ctx, pool, "telemetry_ingest_keys", 1)
	assertCount(t, ctx, pool, "measurements", 1)
	if stats.Snapshot()["node_disabled"] != 1 {
		t.Errorf("counters: %v", stats.Snapshot())
	}
}

func TestPrunePreservesHistory(t *testing.T) {
	ctx, pool, s := setup(t)
	old := sample("bootA", 1, 0)
	old.ReceivedAt = old.ReceivedAt.AddDate(0, 0, -8)
	put(t, ctx, s, old)
	put(t, ctx, s, sample("bootA", 1, 1))
	if err := s.PruneIngestKeys(ctx); err != nil {
		t.Fatal(err)
	}
	assertCount(t, ctx, pool, "telemetry_ingest_keys", 1)
	if _, err := s.Ingest(ctx, old); err != store.ErrDuplicate {
		t.Errorf("replay after pruning: %v", err)
	}
	old.Measurements[0].SensorKey = "different_sensor"
	if _, err := s.Ingest(ctx, old); err != store.ErrDuplicate {
		t.Errorf("reused identity with different metrics after pruning: %v", err)
	}
	assertCount(t, ctx, pool, "telemetry_ingest_keys", 1)
	assertCount(t, ctx, pool, "measurements", 2)
	assertCount(t, ctx, pool, "sensors", 1)
	assertLatest(t, ctx, pool, "bootA", 1, 1)
}

func integrationHandler(t *testing.T, s *store.Store) (*ingest.Handler, *ingest.Stats) {
	t.Helper()
	stats := new(ingest.Stats)
	h, err := ingest.New(s, stats, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return h, stats
}

func apply(t *testing.T, ctx context.Context, h *ingest.Handler, kind, payload string) {
	t.Helper()
	if err := h.HandleMessage(ctx, "env/v1/nodes/node-a/"+kind, []byte(payload)); err != nil {
		t.Fatal(err)
	}
}

func TestTask06REDLatestAdvanced(t *testing.T) {
	ctx, pool, s := setup(t)
	latest := sample("22222222-2222-4222-8222-222222222222", 2, 3)
	result := put(t, ctx, s, latest)
	var sensorID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM sensors WHERE node_id='node-a' AND sensor_key='temp'").Scan(&sensorID); err != nil {
		t.Fatal("read sensor id failed")
	}
	want := []store.SeriesKey{{SensorID: sensorID, SensorKey: "temp", Metric: "temperature"}}
	if !reflect.DeepEqual(result.LatestAdvanced, want) {
		t.Error("newer telemetry returned an incorrect advanced series")
	}
	duplicate, err := s.Ingest(ctx, latest)
	if err != store.ErrDuplicate || len(duplicate.LatestAdvanced) != 0 {
		t.Error("duplicate telemetry advanced latest")
	}
	older := []store.Telemetry{
		sample(latest.BootID, 2, 2),
		sample("11111111-1111-4111-8111-111111111111", 1, 9),
	}
	for _, msg := range older {
		if len(put(t, ctx, s, msg).LatestAdvanced) != 0 {
			t.Error("older telemetry advanced latest")
		}
	}
}

func TestTask06HookAfterCommit(t *testing.T) {
	ctx, pool, s := setup(t)
	handler, _ := integrationHandler(t, s)
	calls := 0
	handler.OnCommitted = func(nodeID string, _ store.IngestResult) {
		calls++
		var count int
		if nodeID != "node-a" || pool.QueryRow(ctx, "SELECT count(*) FROM latest_measurements").Scan(&count) != nil || count != 1 {
			t.Error("callback ran before the latest measurement was visible to another connection")
		}
	}
	payload := `{"schema_version":1,"node_id":"node-a","boot_id":"hookBoot","boot_counter":1,"sequence":1,"time_quality":"unsynced","metrics":[{"sensor_id":"temp","type":"temperature","unit":"Cel","value":20,"quality":"good"}]}`
	apply(t, ctx, handler, "telemetry", payload)
	apply(t, ctx, handler, "telemetry", payload)
	if _, err := pool.Exec(ctx, "ALTER TABLE measurements ADD CHECK (sequence <> 2)"); err != nil {
		t.Fatal("install test constraint failed")
	}
	if err := handler.HandleMessage(ctx, "env/v1/nodes/node-a/telemetry",
		[]byte(strings.Replace(payload, `"sequence":1`, `"sequence":2`, 1))); err == nil {
		t.Error("expected failed write")
	}
	if calls != 1 {
		t.Errorf("callback ran %d times, want once", calls)
	}
}
