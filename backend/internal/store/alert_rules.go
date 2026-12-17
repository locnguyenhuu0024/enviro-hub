package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrRuleConflict = errors.New("alert rule version conflict")
	ErrRuleLimit    = errors.New("alert rule limit reached")
)

type AlertCondition struct {
	Operator    string  `json:"operator"`
	Threshold   float64 `json:"threshold"`
	DurationSec int     `json:"duration_sec"`
}

type AlertRuleInput struct {
	Name     string  `json:"name"`
	Enabled  bool    `json:"enabled"`
	NodeID   string  `json:"node_id"`
	SensorID *string `json:"sensor_id"`
	Metric   string  `json:"metric"`
	AlertCondition
	Recovery       AlertCondition `json:"recovery"`
	CooldownSec    int            `json:"cooldown_sec"`
	NotifyTelegram bool           `json:"notify_telegram"`
}

type AlertRule struct {
	AlertRuleInput
	ID        int64        `json:"id"`
	Version   int          `json:"version"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
	States    []AlertState `json:"states"`
}

type AlertState struct {
	SensorID        string     `json:"sensor_id"`
	State           string     `json:"state"`
	Since           time.Time  `json:"since"`
	ActiveEventID   *int64     `json:"active_event_id"`
	LastValue       *float64   `json:"last_value"`
	LastEffectiveAt *time.Time `json:"last_effective_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

const ruleSelect = `SELECT r.id, r.name, r.enabled, r.node_id, r.sensor_key, metric.key,
 r.operator, r.threshold, r.duration_sec, r.recovery_operator, r.recovery_threshold,
 r.recovery_duration_sec, r.cooldown_sec, r.notify_telegram, r.version, r.created_at, r.updated_at,
 COALESCE((SELECT jsonb_agg(jsonb_build_object(
   'sensor_id', sensor.sensor_key, 'state', st.state, 'since', st.since, 'active_event_id', st.active_event_id,
   'last_value', st.last_value, 'last_effective_at', st.last_effective_at, 'updated_at', st.updated_at
 ) ORDER BY sensor.sensor_key COLLATE "C")
 FROM alert_states st JOIN sensors sensor ON sensor.id = st.sensor_id WHERE st.rule_id = r.id), '[]')
 FROM alert_rules r JOIN metric_types metric ON metric.id = r.metric_type_id`

func scanRule(row pgx.CollectableRow) (AlertRule, error) {
	var r AlertRule
	err := row.Scan(&r.ID, &r.Name, &r.Enabled, &r.NodeID, &r.SensorID, &r.Metric,
		&r.Operator, &r.Threshold, &r.DurationSec, &r.Recovery.Operator, &r.Recovery.Threshold,
		&r.Recovery.DurationSec, &r.CooldownSec, &r.NotifyTelegram, &r.Version, &r.CreatedAt, &r.UpdatedAt, &r.States)
	r.CreatedAt, r.UpdatedAt = r.CreatedAt.UTC(), r.UpdatedAt.UTC()
	for i := range r.States {
		state := &r.States[i]
		state.Since, state.UpdatedAt = state.Since.UTC(), state.UpdatedAt.UTC()
		if state.LastEffectiveAt != nil {
			at := state.LastEffectiveAt.UTC()
			state.LastEffectiveAt = &at
		}
	}
	return r, err
}

type ruleReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func readRule(ctx context.Context, q ruleReader, id int64) (AlertRule, error) {
	rows, err := q.Query(ctx, ruleSelect+` WHERE r.id = $1`, id)
	if err != nil {
		return AlertRule{}, err
	}
	rule, err := pgx.CollectOneRow(rows, scanRule)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return rule, err
}

func (s *Store) AlertRule(ctx context.Context, id int64) (AlertRule, error) {
	return readRule(ctx, s.pool, id)
}

func (s *Store) AlertRules(ctx context.Context, nodeID string) ([]AlertRule, error) {
	rows, err := s.pool.Query(ctx, ruleSelect+` WHERE ($1 = '' OR r.node_id = $1) ORDER BY r.id`, nodeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRule)
}

func ruleValues(r AlertRuleInput) []any {
	return []any{r.Name, r.Enabled, r.NodeID, r.SensorID, r.Metric, r.Operator, r.Threshold, r.DurationSec,
		r.Recovery.Operator, r.Recovery.Threshold, r.Recovery.DurationSec, r.CooldownSec, r.NotifyTelegram}
}

func (s *Store) CreateAlertRule(ctx context.Context, input AlertRuleInput) (AlertRule, error) {
	var rule AlertRule
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize creators so concurrent requests can't exceed the rule cap.
		if _, err := tx.Exec(ctx, `LOCK TABLE alert_rules IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM alert_rules`).Scan(&count); err != nil {
			return err
		}
		if count >= 200 {
			return ErrRuleLimit
		}
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO alert_rules
 (name, enabled, node_id, sensor_key, metric_type_id, operator, threshold, duration_sec,
  recovery_operator, recovery_threshold, recovery_duration_sec, cooldown_sec, notify_telegram)
 VALUES ($1,$2,$3,$4,(SELECT id FROM metric_types WHERE key=$5 AND data_type='numeric'),
         $6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`, ruleValues(input)...).Scan(&id)
		if err != nil {
			return err
		}
		rule, err = readRule(ctx, tx, id)
		return err
	})
	return rule, err
}

func (s *Store) UpdateAlertRule(ctx context.Context, id int64, version int, input AlertRuleInput) (AlertRule, error) {
	var rule AlertRule
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var current int
		err := tx.QueryRow(ctx, `SELECT version FROM alert_rules WHERE id=$1 FOR UPDATE`, id).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if current != version {
			return ErrRuleConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE alert_rules SET name=$1, enabled=$2, node_id=$3, sensor_key=$4,
 metric_type_id=(SELECT id FROM metric_types WHERE key=$5 AND data_type='numeric'),
 operator=$6, threshold=$7, duration_sec=$8, recovery_operator=$9, recovery_threshold=$10,
 recovery_duration_sec=$11, cooldown_sec=$12, notify_telegram=$13, version=version+1, updated_at=now()
 WHERE id=$14`, append(ruleValues(input), id)...); err != nil {
			return err
		}
		if !input.Enabled {
			if err := resolveRuleEvents(ctx, tx, id, "rule_disabled"); err != nil {
				return err
			}
		}
		rule, err = readRule(ctx, tx, id)
		return err
	})
	return rule, err
}

func (s *Store) DeleteAlertRule(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Use the same lock order as update (rule, then events).
		var ruleID int64
		err := tx.QueryRow(ctx, `SELECT id FROM alert_rules WHERE id=$1 FOR UPDATE`, id).Scan(&ruleID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := resolveRuleEvents(ctx, tx, ruleID, "rule_deleted"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM alert_rules WHERE id=$1`, ruleID)
		return err
	})
}

func resolveRuleEvents(ctx context.Context, tx pgx.Tx, id int64, reason string) error {
	_, err := tx.Exec(ctx, `UPDATE alert_events SET state='resolved', resolved_at=now(), resolution=$2,
 revision=revision+1 WHERE rule_id=$1 AND state='firing'`, id, reason)
	return err
}
