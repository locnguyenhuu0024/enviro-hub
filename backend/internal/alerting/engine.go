package alerting

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type Clock interface{ Now() time.Time }

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }

type Engine struct {
	store              *store.Store
	clock              Clock
	log                *slog.Logger
	telegramConfigured bool
	queue              chan string
	queued             sync.Map
	// Set callbacks before serving. They must return without blocking.
	OnTransition func(store.AlertTransition)
	WakeTelegram func()
}

func New(s *store.Store, clock Clock, log *slog.Logger, telegramConfigured bool) *Engine {
	if clock == nil {
		clock = wallClock{}
	}
	return &Engine{store: s, clock: clock, log: log, telegramConfigured: telegramConfigured, queue: make(chan string, 64)}
}

func (e *Engine) Notify(nodeID string) {
	if _, exists := e.queued.LoadOrStore(nodeID, struct{}{}); exists {
		return
	}
	select {
	case e.queue <- nodeID:
	default:
		e.queued.Delete(nodeID)
	}
}

func (e *Engine) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	e.evaluateAndLog(ctx, "")
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.evaluateAndLog(ctx, "")
		case nodeID := <-e.queue:
			e.queued.Delete(nodeID)
			e.evaluateAndLog(ctx, nodeID)
		}
	}
}

func (e *Engine) evaluateAndLog(ctx context.Context, nodeID string) {
	if err := e.Evaluate(ctx, nodeID); err != nil && ctx.Err() == nil {
		e.log.ErrorContext(ctx, "alert evaluation failed", "code", "database")
	}
}

// Evaluate recomputes the selected node. An empty node ID selects all rules.
func (e *Engine) Evaluate(ctx context.Context, nodeID string) error {
	rules, err := e.store.AlertRuleIDs(ctx, nodeID)
	if err != nil {
		return err
	}
	var failures error
	now := e.clock.Now().UTC().Truncate(time.Microsecond)
	for _, id := range rules {
		changes, err := e.store.EvaluateAlertRule(ctx, id, now, func(series store.AlertSeries) store.AlertDecision {
			result := evaluate(series.Rule, series.Samples, series.State, series.Event, now, series.Interval)
			result.Suppression = deliverySuppression(series.Rule, e.telegramConfigured, result.Kind, series.LastFired, now)
			return result
		})
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		e.publish(changes)
	}
	return failures
}

func (e *Engine) ResolveForRule(ctx context.Context, ruleID int64, reason string) error {
	changes, err := e.store.ResolveAlertRule(ctx, ruleID, reason, e.clock.Now().UTC())
	if err == nil {
		e.publish(changes)
	}
	return err
}

func (e *Engine) UpdateRule(ctx context.Context, id int64, version int, input store.AlertRuleInput) (store.AlertRule, error) {
	rule, changes, err := e.store.UpdateAlertRuleWithTransitions(ctx, id, version, input)
	if err == nil {
		e.publish(changes)
		e.Notify(rule.NodeID)
	}
	return rule, err
}

func (e *Engine) DeleteRule(ctx context.Context, id int64) error {
	changes, err := e.store.DeleteAlertRuleWithTransitions(ctx, id)
	if err == nil {
		e.publish(changes)
	}
	return err
}

func (e *Engine) publish(changes []store.AlertTransition) {
	for _, change := range changes {
		if e.OnTransition != nil {
			e.OnTransition(change)
		}
	}
	if len(changes) > 0 && e.WakeTelegram != nil {
		e.WakeTelegram()
	}
}
