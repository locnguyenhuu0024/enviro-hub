package telegram

import (
	"testing"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

func TestVietnameseMessages(t *testing.T) {
	start := time.Date(2026, 12, 17, 7, 30, 0, 0, time.UTC)
	resolved := start.Add(3*time.Hour + 14*time.Minute)
	last := start.Add(32 * time.Minute)
	recoveryValue, lastValue := 27.0, 33.0
	event := store.AlertEvent{NodeID: "drybox-001", SensorID: "dht11", Metric: "humidity", Unit: "%RH",
		TriggerValue: 34, TriggerEffectiveAt: start.Add(time.Hour), TriggeredAt: start.Add(time.Hour),
		ResolvedAt: &resolved, ResolveValue: &recoveryValue}
	delivery := store.TelegramDelivery{Event: &event, RuleName: "Drybox humidity", FireStart: &start,
		Condition: store.AlertCondition{Operator: "gt", Threshold: 30, DurationSec: 3600},
		Recovery:  store.AlertCondition{Operator: "lt", Threshold: 28, DurationSec: 600},
		StaleAt:   &last, StaleValue: &lastValue}
	for _, tc := range []struct{ kind, want string }{
		{"fired", "[EnviroHub] CẢNH BÁO drybox-001/dht11 humidity 34.0 %RH > 30 trong ≥60 phút (từ 17/12 14:30). Rule: Drybox humidity"},
		{"resolved", "[EnviroHub] ĐÃ HỒI PHỤC drybox-001/dht11 humidity 27.0 %RH < 28 trong ≥10 phút. Kéo dài 2h14m"},
		{"data_stale", "[EnviroHub] MẤT DỮ LIỆU drybox-001/dht11 humidity — cảnh báo vẫn mở, giá trị cuối 33.0 %RH lúc 15:02"},
		{"test", "[EnviroHub] Tin nhắn thử"},
	} {
		delivery.Kind = tc.kind
		if got := message(delivery); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.kind, got, tc.want)
		}
	}
}
