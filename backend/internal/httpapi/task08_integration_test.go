//go:build integration

package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/alerting"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/edge"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/ingest"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/realtime"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

func TestTask08CommittedRealtime(t *testing.T) {
	pool := apiTestDB(t)
	s := store.New(pool)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := pool.Exec(ctx, "INSERT INTO nodes (node_id) VALUES ('node-a')"); err != nil {
		t.Fatal("provision test node failed")
	}
	_, err := s.CreateAlertRule(ctx, store.AlertRuleInput{
		Name: "Humidity", Enabled: true, NodeID: "node-a", Metric: "humidity",
		AlertCondition: store.AlertCondition{Operator: "gt", Threshold: 30},
		Recovery:       store.AlertCondition{Operator: "lt", Threshold: 28},
	})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	limiter := edge.NewLimiter()
	hub := realtime.New(testToken, nil, edge.Proxy{}, limiter)
	defer hub.Close()
	publisher := NewMeasurementPublisher(s, hub, logger)
	h, err := ingest.New(s, new(ingest.Stats), logger)
	if err != nil {
		t.Fatal(err)
	}
	h.OnCommitted = publisher.Committed
	engine := alerting.New(s, nil, logger, false)
	engine.OnTransition = func(change store.AlertTransition) { BroadcastAlertTransition(hub, change) }
	server := httptest.NewServer(New(testToken, s, nil, nil, nil, SystemOptions{Hub: hub, Limiter: limiter}))
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+realtime.Path, http.Header{"Authorization": {"Bearer " + testToken}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	read := func(kind string) realtime.Envelope {
		t.Helper()
		var e realtime.Envelope
		if err := conn.ReadJSON(&e); err != nil || e.Type != kind {
			t.Fatalf("expected %s, got %s (%v)", kind, e.Type, err)
		}
		return e
	}
	hello := read("hello")
	ingestSequence := func(sequence int) {
		t.Helper()
		now := time.Now().UTC().Truncate(time.Second)
		payload := fmt.Sprintf(`{"schema_version":1,"node_id":"node-a","boot_id":"boot001","boot_counter":1,"sequence":%d,"time_quality":"synced","timestamp":%q,"metrics":[{"sensor_id":"dht11","type":"humidity","unit":"%%RH","value":34,"quality":"good"}]}`, sequence, now.Format(time.RFC3339))
		if err := h.HandleMessage(ctx, "env/v1/nodes/node-a/telemetry", []byte(payload)); err != nil {
			t.Fatal(err)
		}
	}
	ingestSequence(2)
	publisher.publishPending(ctx)
	measurement := read("measurement")
	if measurement.Seq != hello.Seq+1 {
		t.Fatal("nonconsecutive measurement")
	}
	ingestSequence(1)
	publisher.publishPending(ctx)
	if err := engine.Evaluate(ctx, "node-a"); err != nil {
		t.Fatal(err)
	}
	a := read("alert")
	if a.Seq != measurement.Seq+1 || !strings.Contains(string(a.Data), `"transition":"fired"`) {
		t.Fatalf("out-of-order ingest or missing alert transition: %s", a.Data)
	}
}
