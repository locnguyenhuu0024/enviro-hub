package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) UpdateAlertRuleWithTransitions(ctx context.Context, id int64, version int, input AlertRuleInput) (AlertRule, []AlertTransition, error) {
	var rule AlertRule
	var changes []AlertTransition
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAlertRule(ctx, tx, id); err != nil {
			return err
		}
		current, err := readRule(ctx, tx, id)
		if err != nil {
			return err
		}
		if current.Version != version {
			return ErrRuleConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE alert_rules SET name=$1, enabled=$2, node_id=$3, sensor_key=$4,
 metric_type_id=(SELECT id FROM metric_types WHERE key=$5 AND data_type='numeric'),
 operator=$6, threshold=$7, duration_sec=$8, recovery_operator=$9, recovery_threshold=$10,
 recovery_duration_sec=$11, cooldown_sec=$12, notify_telegram=$13, version=version+1, updated_at=now()
 WHERE id=$14`, append(ruleValues(input), id)...); err != nil {
			return err
		}
		var reason string
		switch {
		case !input.Enabled:
			reason = "rule_disabled"
		case current.NodeID != input.NodeID || current.Metric != input.Metric || !equalAlertField(current.SensorID, input.SensorID):
			reason = "rule_changed"
		}
		if reason != "" {
			changes, err = resolveAlertRule(ctx, tx, id, reason, time.Time{})
			if err != nil {
				return err
			}
		}
		rule, err = readRule(ctx, tx, id)
		return err
	})
	return rule, changes, err
}

func (s *Store) DeleteAlertRuleWithTransitions(ctx context.Context, id int64) ([]AlertTransition, error) {
	var changes []AlertTransition
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAlertRule(ctx, tx, id); err != nil {
			return err
		}
		var err error
		changes, err = resolveAlertRule(ctx, tx, id, "rule_deleted", time.Time{})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM alert_rules WHERE id=$1`, id)
		for _, change := range changes {
			change.Event.RuleID = nil
		}
		return err
	})
	return changes, err
}

func lockAlertRule(ctx context.Context, tx pgx.Tx, id int64) error {
	err := tx.QueryRow(ctx, `SELECT id FROM alert_rules WHERE id=$1 FOR UPDATE`, id).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Store) ResolveAlertRule(ctx context.Context, id int64, reason string, now time.Time) ([]AlertTransition, error) {
	var changes []AlertTransition
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockAlertRule(ctx, tx, id); err != nil {
			return err
		}
		var err error
		changes, err = resolveAlertRule(ctx, tx, id, reason, now)
		return err
	})
	return changes, err
}

func resolveAlertRule(ctx context.Context, tx pgx.Tx, id int64, reason string, now time.Time) ([]AlertTransition, error) {
	var at *time.Time
	if !now.IsZero() {
		at = &now
	}
	rows, err := tx.Query(ctx, `UPDATE alert_events SET state='resolved', resolved_at=COALESCE($3,now()), resolution=$2,
 revision=revision+1 WHERE rule_id=$1 AND state='firing' RETURNING `+alertColumns, id, reason, at)
	if err != nil {
		return nil, err
	}
	events, err := pgx.CollectRows(rows, scanAlert)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM alert_states WHERE rule_id=$1`, id); err != nil {
		return nil, err
	}
	changes := make([]AlertTransition, 0, len(events))
	for i := range events {
		changes = append(changes, AlertTransition{RuleID: id, Kind: "resolved", Event: &events[i]})
	}
	return changes, nil
}
