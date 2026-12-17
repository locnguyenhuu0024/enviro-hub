package ingest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type fakeStore struct {
	nodeErr        error
	writeErr       error
	checks, writes int
	last           store.Telemetry
}

func (f *fakeStore) CheckNode(context.Context, string) error {
	f.checks++
	return f.nodeErr
}

func (f *fakeStore) Ingest(_ context.Context, msg store.Telemetry) (store.IngestResult, error) {
	f.writes++
	f.last = msg
	return store.IngestResult{}, f.writeErr
}

func (f *fakeStore) ApplyNodeMessage(context.Context, string, protocol.Message, time.Time) error {
	f.writes++
	return f.writeErr
}

const telemetryTopic = "env/v1/nodes/node-a/telemetry"

func telemetry(metrics, timeFields string) string {
	return fmt.Sprintf(`{"schema_version":1,"node_id":"node-a","boot_id":"bootA","boot_counter":1,"sequence":1,%s,"metrics":[%s]}`, timeFields, metrics)
}

func metric(sensor, key, unit, value, quality string) string {
	return fmt.Sprintf(`{"sensor_id":%q,"type":%q,"unit":%q,"value":%s,"quality":%q}`, sensor, key, unit, value, quality)
}

func TestRejectionReasons(t *testing.T) {
	unsynced := `"time_quality":"unsynced"`
	good := metric("sensor", "temperature", "Cel", "20", "good")
	valid := telemetry(good, unsynced)
	tests := []struct {
		name           string
		reason         Reason
		topic, payload string
		nodeErr        error
		nodeReads      int
	}{
		{"oversize before topic parse", PayloadTooLarge, "invalid", strings.Repeat("!", 8193), nil, 0},
		{"bad topic", BadTopic, "env/v1/node/node-a/telemetry", valid, nil, 0},
		{"bad schema", SchemaInvalid, telemetryTopic, `{"schema_version":1}`, nil, 0},
		{"sensor error with number", SchemaInvalid, telemetryTopic, telemetry(metric("sensor", "temperature", "Cel", "0", "sensor_error"), unsynced), nil, 0},
		{"good with null", SchemaInvalid, telemetryTopic, telemetry(metric("sensor", "temperature", "Cel", "null", "good"), unsynced), nil, 0},
		{"node mismatch", NodeMismatch, "env/v1/nodes/node-b/telemetry", valid, nil, 0},
		{"unknown node", UnknownNode, telemetryTopic, valid, store.ErrUnknownNode, 1},
		{"disabled node", NodeDisabled, telemetryTopic, valid, store.ErrNodeDisabled, 1},
		{"unknown metric", UnknownMetric, telemetryTopic, telemetry(metric("sensor", "other", "Cel", "20", "good"), unsynced), nil, 1},
		{"bad unit", UnitMismatch, telemetryTopic, telemetry(metric("sensor", "temperature", "F", "20", "good"), unsynced), nil, 1},
		{"bad value type", ValueTypeMismatch, telemetryTopic, telemetry(metric("sensor", "temperature", "Cel", "true", "good"), unsynced), nil, 1},
		{"nonfinite", ValueTypeMismatch, telemetryTopic, telemetry(metric("sensor", "temperature", "Cel", "1e309", "good"), unsynced), nil, 1},
		{"nan literal", SchemaInvalid, telemetryTopic, telemetry(metric("sensor", "temperature", "Cel", "NaN", "good"), unsynced), nil, 0},
		{"duplicate metric", DuplicateMetric, telemetryTopic, telemetry(good+","+good, unsynced), nil, 1},
		{"reserved sensor", ReservedSensor, telemetryTopic, telemetry(metric("_node", "temperature", "Cel", "20", "good"), unsynced), nil, 1},
		{"future timestamp", FutureTimestamp, telemetryTopic, telemetry(good, `"time_quality":"synced","timestamp":"2026-01-01T00:05:01Z"`), nil, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeStore{nodeErr: tc.nodeErr}
			h, stats := testHandler(t, f)
			if err := h.HandleMessage(context.Background(), tc.topic, []byte(tc.payload)); err != nil {
				t.Fatal(err)
			}
			if f.writes != 0 || f.checks != tc.nodeReads {
				t.Errorf("reads=%d, writes=%d, want reads=%d and no writes", f.checks, f.writes, tc.nodeReads)
			}
			counters := stats.Snapshot()
			if len(counters) != 1 || counters[string(tc.reason)] != 1 {
				t.Errorf("counters=%v, want %s=1", counters, tc.reason)
			}
		})
	}
}

func testHandler(t *testing.T, f *fakeStore) (*Handler, *Stats) {
	t.Helper()
	stats := new(Stats)
	h, err := New(f, stats, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	return h, stats
}

func TestIgnoreOtherSuffixes(t *testing.T) {
	f := &fakeStore{}
	h, stats := testHandler(t, f)
	for _, suffix := range []string{"config/set", "config/reported", "commands", "commands/ack", "events", "future"} {
		if err := h.HandleMessage(context.Background(), "env/v1/nodes/node-a/"+suffix, []byte("not JSON")); err != nil {
			t.Fatal(err)
		}
	}
	if f.checks != 0 || f.writes != 0 || len(stats.Snapshot()) != 0 {
		t.Fatalf("ignored messages caused reads=%d, writes=%d, counters=%v", f.checks, f.writes, stats.Snapshot())
	}
}

func TestStorageOutcomesAndBoundaries(t *testing.T) {
	f := &fakeStore{}
	h, stats := testHandler(t, f)
	cfg := h.metrics["temperature"]
	maxValue := 18.0
	cfg.MaxValue = &maxValue
	h.metrics["temperature"] = cfg
	message := telemetry(metric("sensor", "temperature", "Cel", "20", "out_of_range"),
		`"time_quality":"synced","timestamp":"2026-01-01T00:05:00Z"`)
	// Whitespace fills a valid payload to exactly the accepted limit.
	payload := []byte(message + strings.Repeat(" ", 8192-len(message)))
	ctx := context.Background()
	f.writeErr = errors.New("database failed")
	if err := h.HandleMessage(ctx, telemetryTopic, payload); !errors.Is(err, f.writeErr) {
		t.Fatalf("store error must be returned, got %v", err)
	}
	f.writeErr = store.ErrDuplicate
	if err := h.HandleMessage(ctx, telemetryTopic, payload); err != nil {
		t.Fatal(err)
	}
	f.writeErr = nil
	if err := h.HandleMessage(ctx, telemetryTopic, payload); err != nil {
		t.Fatal(err)
	}
	if f.writes != 3 || f.last.Measurements[0].Value != 20.0 || f.last.Measurements[0].Quality != "out_of_range" {
		t.Fatalf("unexpected storage calls or measurement: %d, %+v", f.writes, f.last.Measurements)
	}
	for _, key := range []Reason{StoreError, DuplicateMessage, Accepted} {
		if stats.Snapshot()[string(key)] != 1 {
			t.Errorf("expected one %s event, got %v", key, stats.Snapshot())
		}
	}
}

func TestTypedValue(t *testing.T) {
	if got, ok := typedValue("sample", "text"); !ok || got != "sample" {
		t.Errorf("text value: %v, %t", got, ok)
	}
	if _, ok := typedValue(true, "text"); ok {
		t.Error("accepted boolean as text")
	}
}
