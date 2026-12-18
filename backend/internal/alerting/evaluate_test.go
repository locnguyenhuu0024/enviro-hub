package alerting

import (
	"testing"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func TestDwellAndLateFill(t *testing.T) {
	start := time.Date(2026, 12, 17, 7, 30, 0, 0, time.UTC)
	rule := testRule()
	for _, tc := range []struct {
		name              string
		minutes           int
		gap, fill         bool
		state, transition string
	}{
		{"59 minutes", 59, false, false, "pending", ""},
		{"60 minutes", 60, false, false, "firing", "fired"},
		{"240 second gap", 60, true, false, "pending", ""},
		{"late fill", 60, true, true, "firing", "fired"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := fakeClock{start.Add(time.Duration(tc.minutes) * time.Minute)}
			var samples []sample
			for i := 0; i <= tc.minutes; i++ {
				at := start.Add(time.Duration(i) * time.Minute)
				s := point(at, 34)
				if tc.gap && i >= 30 && i <= 32 {
					if !tc.fill {
						continue
					}
					s.ReceivedAt = clock.Now()
				}
				samples = append(samples, s)
			}
			got := evaluate(rule, samples, store.AlertState{State: "normal"}, nil, clock.Now(), time.Minute)
			if got.State.State != tc.state || got.Kind != tc.transition {
				t.Fatalf("got %q / %q, want %q / %q", got.State.State, got.Kind, tc.state, tc.transition)
			}
		})
	}
}

func TestOpenEventRecoveryAndStaleness(t *testing.T) {
	firedAt := time.Date(2026, 12, 17, 8, 30, 0, 0, time.UTC)
	start := firedAt.Add(time.Minute)
	clock := fakeClock{start.Add(10 * time.Minute)}
	rule := testRule()
	event := store.AlertEvent{State: "firing", TriggeredAt: firedAt, TriggerEffectiveAt: firedAt}
	var samples []sample
	for i := 0; i <= 10; i++ {
		samples = append(samples, point(start.Add(time.Duration(i)*time.Minute), 27))
	}
	t.Run("10 minutes", func(t *testing.T) {
		got := evaluate(rule, samples, store.AlertState{State: "recovering"}, &event, clock.Now(), time.Minute)
		if got.State.State != "normal" || got.Kind != "resolved" {
			t.Fatalf("got %q / %q", got.State.State, got.Kind)
		}
	})
	for _, tc := range []struct {
		name    string
		invalid sample
	}{
		{"hysteresis band", point(clock.Now(), 29)},
		{"sensor error", sample{EffectiveAt: clock.Now(), ReceivedAt: clock.Now(), Quality: "sensor_error"}},
		{"late recovery fill", sample{EffectiveAt: start.Add(5 * time.Minute), ReceivedAt: clock.Now().Add(time.Second), Quality: "good", Value: samples[0].Value}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := append([]sample(nil), samples...)
			index := len(input) - 1
			now := clock.Now()
			if tc.name == "late recovery fill" {
				index = 5
				now = now.Add(time.Second)
			}
			input[index] = tc.invalid
			got := evaluate(rule, input, store.AlertState{State: "recovering"}, &event, now, time.Minute)
			if got.Kind == "resolved" || (tc.name != "late recovery fill" && got.State.State != "firing") {
				t.Fatalf("got %q / %q", got.State.State, got.Kind)
			}
		})
	}
	t.Run("stale once across restart", func(t *testing.T) {
		now := clock.Now().Add(4 * time.Minute)
		got := evaluate(rule, samples, store.AlertState{State: "firing"}, &event, now, time.Minute)
		if got.State.State != "firing" || got.Kind != "data_stale" {
			t.Fatalf("got %q / %q", got.State.State, got.Kind)
		}
		event.DataStaleSince = &now
		got = evaluate(rule, samples, got.State, &event, now.Add(time.Minute), time.Minute)
		if got.State.State != "firing" || got.Kind != "" {
			t.Fatalf("got %q / %q", got.State.State, got.Kind)
		}
	})
}

func TestCooldown(t *testing.T) {
	now := time.Date(2026, 12, 17, 8, 30, 0, 0, time.UTC)
	rule := testRule()
	last := now.Add(-9 * time.Minute)
	if got := deliverySuppression(rule, true, "fired", &last, now); got != "cooldown" {
		t.Fatalf("suppression = %q, want cooldown", got)
	}
	last = now.Add(-10 * time.Minute)
	if got := deliverySuppression(rule, true, "fired", &last, now); got != "" {
		t.Fatalf("suppression = %q at boundary", got)
	}
}

func TestFreshnessQualityAndZeroDuration(t *testing.T) {
	now := time.Date(2026, 12, 17, 8, 30, 0, 0, time.UTC)
	rule := testRule()
	rule.DurationSec, rule.Recovery.DurationSec = 0, 0
	old := point(now.Add(-3*time.Minute), 31)
	old.Quality = "uncertain"
	previous := store.AlertState{State: "normal"}
	got := evaluate(rule, []sample{old}, previous, nil, now, time.Minute)
	if got.Kind != "fired" {
		t.Fatalf("got %q at the freshness boundary", got.Kind)
	}
	got = evaluate(rule, []sample{old}, previous, nil, now.Add(time.Second), time.Minute)
	if got.State.State != "no_data" || got.Kind != "" {
		t.Fatalf("got %q / %q with no fresh data", got.State.State, got.Kind)
	}
	event := store.AlertEvent{TriggeredAt: now.Add(-time.Minute)}
	recovery := point(now, 27)
	recovery.Quality = "out_of_range"
	got = evaluate(rule, []sample{recovery}, store.AlertState{}, &event, now, time.Minute)
	if got.Kind != "resolved" {
		t.Fatalf("got %q on the first qualifying fresh value", got.Kind)
	}
	recovery.Late = true
	got = evaluate(rule, []sample{recovery}, store.AlertState{}, &event, now, time.Minute)
	if got.Kind != "" || got.State.State != "firing" {
		t.Fatalf("got %q / %q on a late sample", got.State.State, got.Kind)
	}
}

func testRule() store.AlertRule {
	return store.AlertRule{AlertRuleInput: store.AlertRuleInput{
		Enabled: true, NotifyTelegram: true, CooldownSec: 600, Name: "Humidity",
		AlertCondition: store.AlertCondition{Operator: "gt", Threshold: 30, DurationSec: 3600},
		Recovery:       store.AlertCondition{Operator: "lt", Threshold: 28, DurationSec: 600},
	}}
}

func point(at time.Time, value float64) sample {
	return sample{EffectiveAt: at, ReceivedAt: at, Quality: "good", Value: &value}
}
