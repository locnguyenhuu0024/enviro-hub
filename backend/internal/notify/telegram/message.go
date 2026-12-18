package telegram

import (
	"fmt"
	"time"
	_ "time/tzdata"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

var messageZone = func() *time.Location {
	zone, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		panic("embedded Asia/Ho_Chi_Minh time zone unavailable")
	}
	return zone
}()

func message(delivery store.TelegramDelivery) string {
	if delivery.Kind == "test" {
		return "[EnviroHub] Tin nhắn thử"
	}
	event := delivery.Event
	if event == nil {
		return ""
	}
	target := event.NodeID + "/" + event.SensorID + " " + event.Metric
	switch delivery.Kind {
	case "fired":
		start := event.TriggerEffectiveAt.Add(-time.Duration(delivery.Condition.DurationSec) * time.Second)
		if delivery.FireStart != nil {
			start = *delivery.FireStart
		}
		return fmt.Sprintf("[EnviroHub] CẢNH BÁO %s %.1f %s %s %g trong ≥%s (từ %s). Rule: %s",
			target, event.TriggerValue, event.Unit, symbol(delivery.Condition.Operator), delivery.Condition.Threshold,
			dwell(delivery.Condition.DurationSec), start.In(messageZone).Format("02/01 15:04"), delivery.RuleName)
	case "resolved":
		if event.ResolveValue == nil || event.ResolvedAt == nil {
			return ""
		}
		return fmt.Sprintf("[EnviroHub] ĐÃ HỒI PHỤC %s %.1f %s %s %g trong ≥%s. Kéo dài %s",
			target, *event.ResolveValue, event.Unit, symbol(delivery.Recovery.Operator), delivery.Recovery.Threshold,
			dwell(delivery.Recovery.DurationSec), elapsed(event.ResolvedAt.Sub(event.TriggeredAt)))
	case "data_stale":
		value, at := event.TriggerValue, event.TriggerEffectiveAt
		if delivery.StaleValue != nil && delivery.StaleAt != nil {
			value, at = *delivery.StaleValue, *delivery.StaleAt
		}
		return fmt.Sprintf("[EnviroHub] MẤT DỮ LIỆU %s — cảnh báo vẫn mở, giá trị cuối %.1f %s lúc %s",
			target, value, event.Unit, at.In(messageZone).Format("15:04"))
	}
	return ""
}

func symbol(operator string) string {
	if operator == "gt" {
		return ">"
	}
	return "<"
}

func dwell(seconds int) string {
	if seconds < 60 {
		return fmt.Sprintf("%d giây", seconds)
	}
	if seconds%60 == 0 {
		return fmt.Sprintf("%d phút", seconds/60)
	}
	return fmt.Sprintf("%d phút %d giây", seconds/60, seconds%60)
}

func elapsed(span time.Duration) string {
	switch {
	case span >= time.Hour:
		return fmt.Sprintf("%dh%dm", span/time.Hour, span%time.Hour/time.Minute)
	case span >= time.Minute:
		return fmt.Sprintf("%dm", span/time.Minute)
	default:
		return fmt.Sprintf("%ds", span/time.Second)
	}
}
