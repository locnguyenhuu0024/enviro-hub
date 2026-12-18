package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type AlertSample struct {
	ID                      int64
	Value                   *float64
	Quality                 string
	EffectiveAt, ReceivedAt time.Time
	Late                    bool
}

type AlertSeries struct {
	Rule      AlertRule
	State     AlertState
	Event     *AlertEvent
	Samples   []AlertSample
	Interval  time.Duration
	LastFired *time.Time
}

type AlertDecision struct {
	State       AlertState
	Kind        string
	RunStart    time.Time
	Suppression string
}

// AlertTransition contains only changes visible after the enclosing transaction commits.
type AlertTransition struct {
	RuleID int64
	Kind   string
	Event  *AlertEvent
	State  *AlertState
}

func (s *Store) AlertRuleIDs(ctx context.Context, nodeID string) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM alert_rules WHERE ($1='' OR node_id=$1) ORDER BY id`, nodeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (s *Store) EvaluateAlertRule(ctx context.Context, id int64, now time.Time, evaluate func(AlertSeries) AlertDecision) ([]AlertTransition, error) {
	var changes []AlertTransition
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Rule edits, deletes and evaluations take this lock before changing any events.
		if err := lockAlertRule(ctx, tx, id); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil
			}
			return err
		}
		rule, err := readRule(ctx, tx, id)
		if err != nil {
			return err
		}
		if !rule.Enabled {
			changes, err = resolveAlertRule(ctx, tx, id, "rule_disabled", now)
			return err
		}
		var enabled bool
		var intervalSec int
		err = tx.QueryRow(ctx, `SELECT enabled, sample_interval_sec FROM nodes WHERE node_id=$1`, rule.NodeID).
			Scan(&enabled, &intervalSec)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // A seeded rule can predate the node and its sensors.
		}
		if err != nil {
			return err
		}
		if !enabled {
			changes, err = resolveAlertRule(ctx, tx, id, "node_disabled", now)
			return err
		}
		var metricID int64
		var unit string
		if err := tx.QueryRow(ctx, `SELECT id, canonical_unit FROM metric_types WHERE key=$1`, rule.Metric).
			Scan(&metricID, &unit); err != nil {
			return err
		}
		sensors, err := alertSensors(ctx, tx, rule, metricID)
		if err != nil {
			return err
		}
		states := make(map[string]AlertState, len(rule.States))
		for _, state := range rule.States {
			states[state.SensorID] = state
		}
		interval := time.Duration(intervalSec) * time.Second
		window := time.Duration(max(rule.DurationSec, rule.Recovery.DurationSec))*time.Second + 3*interval
		for _, sensor := range sensors {
			series := AlertSeries{Rule: rule, State: states[sensor.Key], Interval: interval}
			series.State.SensorID = sensor.Key
			series.Event, err = openAlert(ctx, tx, id, sensor.Key)
			if err != nil {
				return err
			}
			series.Samples, err = alertSamples(ctx, tx, sensor.ID, metricID, now.Add(-window), now, series.Event != nil)
			if err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT max(d.created_at)
 FROM notification_deliveries d JOIN alert_events e ON e.id=d.alert_event_id
 WHERE e.rule_id=$1 AND e.sensor_key=$2 AND d.kind='fired'
 AND d.status<>'suppressed'`, id, sensor.Key).Scan(&series.LastFired); err != nil {
				return err
			}
			change, err := applyAlertDecision(ctx, tx, series, sensor.ID, unit, now, evaluate(series))
			if err != nil {
				return err
			}
			if change.Event != nil || change.State != nil {
				changes = append(changes, change)
			}
		}
		return nil
	})
	return changes, err
}

type alertSensor struct {
	ID  int64
	Key string
}

func alertSensors(ctx context.Context, tx pgx.Tx, rule AlertRule, metricID int64) ([]alertSensor, error) {
	rows, err := tx.Query(ctx, `SELECT s.id, s.sensor_key FROM sensors s WHERE s.node_id=$1
 AND ($2::text IS NULL OR s.sensor_key=$2)
 AND ($2 IS NOT NULL
   OR EXISTS (SELECT 1 FROM measurements m WHERE m.sensor_id=s.id AND m.metric_type_id=$3)
   OR EXISTS (SELECT 1 FROM alert_states st WHERE st.rule_id=$4 AND st.sensor_id=s.id)
   OR EXISTS (SELECT 1 FROM alert_events e WHERE e.rule_id=$4 AND e.sensor_key=s.sensor_key AND e.state='firing'))
 ORDER BY s.id`, rule.NodeID, rule.SensorID, metricID, rule.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[alertSensor])
}

func openAlert(ctx context.Context, tx pgx.Tx, ruleID int64, key string) (*AlertEvent, error) {
	rows, err := tx.Query(ctx, `SELECT `+alertColumns+` FROM alert_events WHERE rule_id=$1 AND sensor_key=$2 AND state='firing'`, ruleID, key)
	if err != nil {
		return nil, err
	}
	event, err := pgx.CollectOneRow(rows, scanAlert)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &event, err
}

func alertSamples(ctx context.Context, tx pgx.Tx, sensorID, metricID int64, from, now time.Time, recovery bool) ([]AlertSample, error) {
	// Keep one older valid reading for stale context. It cannot join a dwell run.
	rows, err := tx.Query(ctx, `WITH points AS (
  SELECT id,value_num,quality,effective_at,received_at,boot_id,boot_counter,sequence
  FROM measurements WHERE sensor_id=$1 AND metric_type_id=$2
    AND effective_at BETWEEN $3 AND $4 AND received_at<=$4
  UNION ALL
  (SELECT id,value_num,quality,effective_at,received_at,boot_id,boot_counter,sequence
   FROM measurements WHERE sensor_id=$1 AND metric_type_id=$2
     AND effective_at<$3 AND received_at<=$4 AND value_num IS NOT NULL
   ORDER BY effective_at DESC, boot_counter DESC, sequence DESC, id DESC LIMIT 1)
 )
 SELECT p.id,p.value_num,p.quality,p.effective_at,p.received_at,
   CASE WHEN $5 THEN
     (COALESCE(max(p.boot_counter) OVER arrival > p.boot_counter, false)
       AND NOT COALESCE(p.boot_counter=l.boot_counter AND p.boot_id=l.boot_id
                        AND p.sequence<=l.sequence AND p.received_at<=l.received_at, false))
     OR COALESCE(max(p.effective_at) OVER arrival > p.effective_at, false)
     OR COALESCE(max(p.sequence) OVER boot_arrival > p.sequence, false)
   ELSE false END
 FROM points p LEFT JOIN latest_measurements l ON l.sensor_id=$1 AND l.metric_type_id=$2 AND l.received_at<=$4
 WINDOW arrival AS (ORDER BY p.received_at,p.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),
        boot_arrival AS (PARTITION BY p.boot_id,p.boot_counter ORDER BY p.received_at,p.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING)
 ORDER BY p.effective_at,p.boot_counter,p.sequence,p.id`, sensorID, metricID, from, now, recovery)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AlertSample, error) {
		sample, err := pgx.RowToStructByPos[AlertSample](row)
		sample.EffectiveAt, sample.ReceivedAt = sample.EffectiveAt.UTC(), sample.ReceivedAt.UTC()
		return sample, err
	})
}

type telegramEventData struct {
	FireStart  *time.Time      `json:"fire_start,omitempty"`
	Recovery   *AlertCondition `json:"recovery,omitempty"`
	StaleAt    *time.Time      `json:"stale_at,omitempty"`
	StaleValue *float64        `json:"stale_value,omitempty"`
}

func applyAlertDecision(ctx context.Context, tx pgx.Tx, series AlertSeries, sensorID int64, unit string, now time.Time, decision AlertDecision) (AlertTransition, error) {
	change := AlertTransition{RuleID: series.Rule.ID}
	state := decision.State
	state.ActiveEventID = nil
	var eventID int64
	if series.Event != nil {
		eventID = series.Event.ID
		state.ActiveEventID = &eventID
	}
	var err error
	switch decision.Kind {
	case "fired":
		snapshot := struct {
			Name string `json:"name"`
			AlertCondition
			Recovery    AlertCondition    `json:"recovery"`
			CooldownSec int               `json:"cooldown_sec"`
			Telegram    telegramEventData `json:"_telegram"`
		}{series.Rule.Name, series.Rule.AlertCondition, series.Rule.Recovery, series.Rule.CooldownSec,
			telegramEventData{FireStart: &decision.RunStart}}
		err = tx.QueryRow(ctx, `INSERT INTO alert_events
 (rule_id,rule_snapshot,node_id,sensor_key,metric_key,unit,state,triggered_at,trigger_value,trigger_effective_at)
 VALUES ($1,$2,$3,$4,$5,$6,'firing',$7,$8,$9) RETURNING id`,
			series.Rule.ID, snapshot, series.Rule.NodeID, state.SensorID, series.Rule.Metric, unit,
			now, state.LastValue, state.LastEffectiveAt).Scan(&eventID)
		state.ActiveEventID = &eventID
	case "resolved":
		_, err = tx.Exec(ctx, `UPDATE alert_events SET state='resolved', resolved_at=$2, resolution='recovered',
 resolve_value=$3, revision=revision+1, rule_snapshot=`+mergeTelegramData("$4")+` WHERE id=$1`,
			eventID, now, state.LastValue, telegramEventData{Recovery: &series.Rule.Recovery})
		state.ActiveEventID = nil
	case "data_stale":
		value, at := state.LastValue, state.LastEffectiveAt
		if value == nil {
			value, at = &series.Event.TriggerValue, &series.Event.TriggerEffectiveAt
		}
		_, err = tx.Exec(ctx, `UPDATE alert_events SET data_stale_since=$2, revision=revision+1,
 rule_snapshot=`+mergeTelegramData("$3")+` WHERE id=$1`, eventID, now, telegramEventData{StaleValue: value, StaleAt: at})
	}
	if err != nil {
		return change, err
	}
	if decision.Kind != "" {
		status := "pending"
		var reason *string
		if decision.Suppression != "" {
			status, reason = "suppressed", &decision.Suppression
		}
		if _, err := tx.Exec(ctx, `INSERT INTO notification_deliveries
 (alert_event_id,channel,kind,status,last_error,created_at,next_attempt_at)
 VALUES ($1,'telegram',$2,$3,$4,$5,$5)`, eventID, decision.Kind, status, reason, now); err != nil {
			return change, err
		}
		event, err := readAlert(ctx, tx, eventID)
		if err != nil {
			return change, err
		}
		change.Kind, change.Event = decision.Kind, &event
	}

	old := series.State
	stateChanged := state.State != old.State || !state.Since.Equal(old.Since) || !equalAlertField(state.ActiveEventID, old.ActiveEventID)
	if stateChanged || !equalAlertField(state.LastValue, old.LastValue) || !equalAlertField(state.LastEffectiveAt, old.LastEffectiveAt) {
		state.UpdatedAt = now
		_, err = tx.Exec(ctx, `INSERT INTO alert_states
 (rule_id,sensor_id,state,since,active_event_id,last_value,last_effective_at,updated_at)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (rule_id,sensor_id) DO UPDATE SET
 state=EXCLUDED.state,since=EXCLUDED.since,active_event_id=EXCLUDED.active_event_id,last_value=EXCLUDED.last_value,
 last_effective_at=EXCLUDED.last_effective_at,updated_at=EXCLUDED.updated_at`, series.Rule.ID, sensorID,
			state.State, state.Since, state.ActiveEventID, state.LastValue, state.LastEffectiveAt, state.UpdatedAt)
	}
	if stateChanged {
		change.State = &state
	}
	return change, err
}

// The private field holds transition rendering inputs in the existing schema.
// AlertEvent readers expose only the fire-time rule snapshot.
func mergeTelegramData(parameter string) string {
	return `jsonb_set(rule_snapshot, '{_telegram}',
 COALESCE(rule_snapshot->'_telegram','{}'::jsonb) || ` + parameter + `::jsonb)`
}

func equalAlertField[T comparable](a, b *T) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}
