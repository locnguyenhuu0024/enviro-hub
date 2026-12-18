package alerting

import (
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type sample = store.AlertSample

func evaluate(rule store.AlertRule, samples []sample, previous store.AlertState, event *store.AlertEvent, now time.Time, interval time.Duration) store.AlertDecision {
	result := store.AlertDecision{State: previous}
	if result.State.State == "" {
		setState(&result, "normal", now)
	}
	tolerance := 3 * interval
	window := now.Add(-duration(max(rule.DurationSec, rule.Recovery.DurationSec)) - tolerance)
	var latest sample
	result.State.LastValue, result.State.LastEffectiveAt = nil, nil
	for i := len(samples) - 1; i >= 0; i-- {
		if valid(samples[i]) {
			latest = samples[i]
			result.State.LastValue, result.State.LastEffectiveAt = latest.Value, &latest.EffectiveAt
			break
		}
	}
	fresh := latest.Value != nil && now.Sub(latest.ReceivedAt) <= tolerance
	if event == nil {
		if !fresh {
			setState(&result, "no_data", now)
			return result
		}
		start := runStart(samples, rule.AlertCondition, window, tolerance, false)
		switch {
		case start.IsZero():
			setState(&result, "normal", now)
		case now.Sub(start) < duration(rule.DurationSec):
			setState(&result, "pending", start)
		default:
			setState(&result, "firing", now)
			result.Kind, result.RunStart = "fired", start
		}
		return result
	}

	// The persisted event is authoritative if its state row is missing.
	if previous.State != "firing" && previous.State != "recovering" {
		setState(&result, "firing", event.TriggeredAt)
	}
	if !fresh {
		if event.DataStaleSince == nil {
			result.Kind = "data_stale"
		}
		return result
	}
	// Only readings after the event opened can contribute to recovery.
	window = later(window, event.TriggeredAt.Add(time.Nanosecond))
	start := runStart(samples, rule.Recovery, window, tolerance, true)
	switch {
	case start.IsZero():
		setState(&result, "firing", now)
	case now.Sub(start) < duration(rule.Recovery.DurationSec):
		setState(&result, "recovering", start)
	default:
		setState(&result, "normal", now)
		result.Kind = "resolved"
	}
	return result
}

func setState(result *store.AlertDecision, state string, since time.Time) {
	if result.State.State != state || state == "pending" || state == "recovering" {
		result.State.State, result.State.Since = state, since
	}
}

func runStart(samples []sample, condition store.AlertCondition, window time.Time, tolerance time.Duration, recovery bool) time.Time {
	var start time.Time
	// Earlier samples received after a later sample cannot extend a recovery run.
	var next sample
	for i := len(samples) - 1; i >= 0; i-- {
		s := samples[i]
		if s.EffectiveAt.Before(window) || !valid(s) || !matches(*s.Value, condition) {
			break
		}
		if !start.IsZero() && start.Sub(s.EffectiveAt) > tolerance {
			break
		}
		if recovery && (s.Late || (!next.ReceivedAt.IsZero() &&
			(s.ReceivedAt.After(next.ReceivedAt) || (s.ReceivedAt.Equal(next.ReceivedAt) && s.ID > next.ID)))) {
			break
		}
		start, next = s.EffectiveAt, s
	}
	return start
}

func valid(s sample) bool {
	return s.Value != nil && (s.Quality == "good" || s.Quality == "uncertain" || s.Quality == "out_of_range")
}

func matches(value float64, condition store.AlertCondition) bool {
	return (condition.Operator == "gt" && value > condition.Threshold) ||
		(condition.Operator == "lt" && value < condition.Threshold)
}

func duration(seconds int) time.Duration { return time.Duration(seconds) * time.Second }

func later(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}

func deliverySuppression(rule store.AlertRule, configured bool, kind string, previous *time.Time, now time.Time) string {
	switch {
	case !configured:
		return "not_configured"
	case !rule.NotifyTelegram:
		return "rule_notifications_disabled"
	case kind == "fired" && rule.CooldownSec > 0 && previous != nil && now.Sub(*previous) < duration(rule.CooldownSec):
		return "cooldown"
	default:
		return ""
	}
}
