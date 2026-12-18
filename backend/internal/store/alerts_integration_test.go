//go:build integration

package store_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/alerting"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/config"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/notify/telegram"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type alertClock struct{ now time.Time }

func (c *alertClock) Now() time.Time { return c.now }

func TestAlertRestartRecoveryAndTelegram(t *testing.T) {
	ctx, pool, s := setup(t)
	if _, err := pool.Exec(ctx, `INSERT INTO nodes(node_id) VALUES ('drybox-001')`); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Truncate(time.Minute).Add(-71 * time.Minute)
	clock := &alertClock{start}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := alerting.New(s, clock, log, true)
	var changes []store.AlertTransition
	engine.OnTransition = func(change store.AlertTransition) {
		if change.Event != nil {
			committed, err := s.Alert(ctx, change.Event.ID)
			if err != nil || committed.Revision != change.Event.Revision || strings.Contains(string(committed.RuleSnapshot), "_telegram") {
				t.Error("transition callback did not observe its committed public event")
			}
		}
		changes = append(changes, change)
	}
	putHumidity := func(sequence int, received time.Time, value float64) {
		t.Helper()
		at := start.Add(time.Duration(sequence) * time.Minute)
		put(t, ctx, s, store.Telemetry{NodeID: "drybox-001", BootID: "boot1", BootCounter: 1, Sequence: int64(sequence),
			MeasuredAt: &at, ReceivedAt: received, TimeQuality: "synced",
			Measurements: []store.Measurement{{SensorKey: "dht11", DriverType: "dht11", MetricKey: "humidity", Quality: "good", Value: value}}})
	}
	evaluate := func() {
		t.Helper()
		if err := engine.Evaluate(ctx, "drybox-001"); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i <= 60; i++ {
		if i < 30 || i > 32 {
			putHumidity(i, start.Add(time.Duration(i)*time.Minute), 34)
		}
	}
	clock.now = start.Add(time.Hour)
	evaluate()
	if len(changes) != 1 || changes[0].State == nil || changes[0].State.State != "pending" {
		t.Fatalf("expected pending across the 240-second gap, got %+v", changes)
	}
	for i := 30; i <= 32; i++ {
		putHumidity(i, clock.now, 34)
	}
	evaluate()
	if len(changes) != 2 || changes[1].Kind != "fired" || changes[1].Event == nil {
		t.Fatalf("expected one fire on late fill, got %+v", changes)
	}
	id := changes[1].Event.ID
	callback := engine.OnTransition
	engine = alerting.New(s, clock, log, true)
	engine.OnTransition = callback
	evaluate()
	if len(changes) != 2 {
		t.Fatal("restart duplicated a transition")
	}
	for i := 61; i <= 71; i++ {
		clock.now = start.Add(time.Duration(i) * time.Minute)
		putHumidity(i, clock.now, 27)
	}
	evaluate()
	events, err := s.Alerts(ctx, store.AlertQuery{State: "all", NodeID: "drybox-001", Limit: 10})
	if err != nil || len(events) != 1 || events[0].ID != id ||
		events[0].Resolution == nil || *events[0].Resolution != "recovered" {
		t.Fatalf("expected the original event to recover, got %+v, %v", events, err)
	}

	messages := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error("decode fake Telegram payload failed")
		}
		messages <- body.Text
	}))
	defer server.Close()
	stop := runTelegramWorker(ctx, s, config.Telegram{BaseURL: server.URL, BotToken: "fake-token", ChatID: "fake-chat"}, log)
	defer stop()
	vietnam := time.FixedZone("UTC+07", 7*60*60)
	for _, expected := range []string{
		fmt.Sprintf("[EnviroHub] CẢNH BÁO drybox-001/dht11 humidity 34.0 %%RH > 30 trong ≥60 phút (từ %s). Rule: Drybox humidity",
			start.In(vietnam).Format("02/01 15:04")),
		"[EnviroHub] ĐÃ HỒI PHỤC drybox-001/dht11 humidity 27.0 %RH < 28 trong ≥10 phút. Kéo dài 11m",
	} {
		select {
		case actual := <-messages:
			if actual != expected {
				t.Fatalf("message = %q, want %q", actual, expected)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for Telegram")
		}
	}
	until := time.Now().Add(3 * time.Second)
	for {
		var sent, total int
		if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='sent' AND attempts=1), count(*)
 FROM notification_deliveries WHERE alert_event_id=$1`, id).Scan(&sent, &total); err != nil {
			t.Fatal(err)
		}
		if sent == 2 && total == 2 {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("expected two completed deliveries, got %d sent, %d total", sent, total)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTelegramNetworkFailurePersistsOnlyCode(t *testing.T) {
	ctx, pool, s := setup(t)
	if err := s.QueueTelegramTest(ctx); err != nil {
		t.Fatal(err)
	}
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	target.Close()
	cfg := config.Telegram{BaseURL: target.URL, BotToken: "fake-credential-123", ChatID: "fake-recipient-456"}
	var logs bytes.Buffer
	stop := runTelegramWorker(ctx, s, cfg, slog.New(slog.NewTextHandler(&logs, nil)))
	defer stop()
	until := time.Now().Add(3 * time.Second)
	var stored string
	for {
		var status string
		var attempts int
		if err := pool.QueryRow(ctx, `SELECT status,attempts,to_jsonb(d)::text FROM notification_deliveries d WHERE kind='test'`).
			Scan(&status, &attempts, &stored); err != nil {
			t.Fatal(err)
		}
		if status == "pending" && attempts == 1 {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("failed attempt was not rescheduled: %s / %d", status, attempts)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	if !strings.Contains(stored, `"last_error": "network"`) || !strings.Contains(logs.String(), "code=network") {
		t.Fatal("network failure was not mapped to a code")
	}
	for _, secret := range []string{cfg.BotToken, cfg.ChatID, cfg.BaseURL} {
		if strings.Contains(stored, secret) || strings.Contains(logs.String(), secret) {
			t.Fatal("network failure exposed a credential or URL")
		}
	}
}

func runTelegramWorker(ctx context.Context, s *store.Store, cfg config.Telegram, log *slog.Logger) func() {
	worker := telegram.New(s, cfg, log)
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(workerCtx)
	}()
	return func() {
		cancel()
		<-done
	}
}

func TestAlertStalenessAndAdministrativeResolutions(t *testing.T) {
	ctx, pool, s := setup(t)
	at := time.Now().UTC().Truncate(time.Second)
	clock := &alertClock{at}
	engine := alerting.New(s, clock, slog.Default(), false)
	rule, err := s.CreateAlertRule(ctx, store.AlertRuleInput{Name: "Temperature", Enabled: true, NodeID: "node-a", Metric: "temperature",
		AlertCondition: store.AlertCondition{Operator: "gt", Threshold: 20},
		Recovery:       store.AlertCondition{Operator: "lt", Threshold: 19}, NotifyTelegram: true})
	if err != nil {
		t.Fatal(err)
	}
	msg := sample("boot1", 1, 0)
	msg.ReceivedAt = at
	put(t, ctx, s, msg)
	var events []store.AlertEvent
	engine.OnTransition = func(change store.AlertTransition) {
		if change.Event != nil {
			events = append(events, *change.Event)
		}
	}
	evaluate := func() {
		t.Helper()
		if err := engine.Evaluate(ctx, "node-a"); err != nil {
			t.Fatal(err)
		}
	}
	evaluate()
	clock.now = at.Add(4 * time.Minute)
	evaluate()
	evaluate()
	if len(events) != 2 || events[1].ID != events[0].ID || events[1].State != "firing" || events[1].DataStaleSince == nil {
		t.Fatalf("expected one stale alert with the original event still open, got %+v", events)
	}
	input := rule.AlertRuleInput
	input.Threshold = 21
	rule, err = engine.UpdateRule(ctx, rule.ID, rule.Version, input)
	if err != nil || len(events) != 2 {
		t.Fatalf("threshold update resolved the event: %v", err)
	}
	input.Metric = "humidity"
	_, err = engine.UpdateRule(ctx, rule.ID, rule.Version, input)
	if err != nil || len(events) != 3 || events[2].Resolution == nil || *events[2].Resolution != "rule_changed" {
		t.Fatalf("scope update did not resolve the event: %v", err)
	}
	var total, suppressed, stale int
	if err := pool.QueryRow(ctx, `SELECT count(*),
 count(*) FILTER (WHERE status='suppressed' AND last_error='not_configured' AND attempts=0),
 count(*) FILTER (WHERE kind='data_stale') FROM notification_deliveries WHERE alert_event_id=$1`,
		events[0].ID).Scan(&total, &suppressed, &stale); err != nil || total != 2 || suppressed != 2 || stale != 1 {
		t.Fatalf("unexpected outbox rows: total=%d suppressed=%d stale=%d, %v", total, suppressed, stale, err)
	}
	input.Metric = "temperature"
	_, err = s.CreateAlertRule(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	msg.Sequence++
	msg.ReceivedAt = clock.now
	put(t, ctx, s, msg)
	evaluate()
	if err := s.DisableNode(ctx, "node-a"); err != nil {
		t.Fatal(err)
	}
	evaluate()
	if len(events) != 5 || events[4].Resolution == nil || *events[4].Resolution != "node_disabled" {
		t.Fatalf("node disable did not resolve the event: %+v", events)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notification_deliveries WHERE alert_event_id=$1`,
		events[4].ID).Scan(&total); err != nil || total != 1 {
		t.Fatalf("node disable enqueued a delivery: total=%d, %v", total, err)
	}
}

func TestTelegramOutboxLeasesAndSuppression(t *testing.T) {
	ctx, pool, s := setup(t)
	if err := s.QueueTelegramTest(ctx); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(time.Second)
	claim := func(at time.Time, configured bool) *store.TelegramDelivery {
		t.Helper()
		row, err := s.ClaimTelegramDelivery(ctx, at, configured)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	first := claim(now, true)
	if first == nil || first.Attempts != 1 || claim(now, true) != nil {
		t.Fatal("concurrent claim was not excluded by the lease")
	}
	second := claim(now.Add(31*time.Second), true)
	if second == nil || second.ID != first.ID || second.Attempts != 2 {
		t.Fatal("expired lease was not reclaimed")
	}
	if err := s.FinishTelegramDelivery(ctx, *first, store.TelegramDeliveryResult{Status: "failed", Code: "network", NextAttemptAt: now}); err != nil {
		t.Fatal(err)
	}
	retryAt := now.Add(38 * time.Second)
	if err := s.FinishTelegramDelivery(ctx, *second, store.TelegramDeliveryResult{Status: "pending", Code: "http_429", NextAttemptAt: retryAt}); err != nil {
		t.Fatal(err)
	}
	if claim(retryAt.Add(-time.Second), true) != nil || claim(retryAt, false) != nil {
		t.Fatal("retry claimed before its due time or while disabled")
	}
	var status, code string
	if err := pool.QueryRow(ctx, `SELECT status,last_error FROM notification_deliveries WHERE id=$1`, first.ID).
		Scan(&status, &code); err != nil || status != "suppressed" || code != "not_configured" {
		t.Fatalf("delivery = %q / %q, %v", status, code, err)
	}
}
