package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type AlertEvent struct {
	ID                 int64           `json:"id"`
	RuleID             *int64          `json:"rule_id"`
	RuleSnapshot       json.RawMessage `json:"rule_snapshot"`
	NodeID             string          `json:"node_id"`
	SensorID           string          `json:"sensor_id"`
	Metric             string          `json:"metric"`
	Unit               string          `json:"unit"`
	State              string          `json:"state"`
	TriggeredAt        time.Time       `json:"triggered_at"`
	TriggerValue       float64         `json:"trigger_value"`
	TriggerEffectiveAt time.Time       `json:"trigger_effective_at"`
	ResolvedAt         *time.Time      `json:"resolved_at"`
	Resolution         *string         `json:"resolution"`
	ResolveValue       *float64        `json:"resolve_value"`
	DataStaleSince     *time.Time      `json:"data_stale_since"`
	AcknowledgedAt     *time.Time      `json:"acknowledged_at"`
	Revision           int             `json:"revision"`
}

type AlertQuery struct {
	State, NodeID string
	RuleID        *int64
	From, To      *time.Time
	AfterAt       *time.Time
	AfterID       int64
	Limit         int
}

const alertColumns = `id, rule_id, rule_snapshot - '_telegram', node_id, sensor_key, metric_key, unit, state,
 triggered_at, trigger_value, trigger_effective_at, resolved_at, resolution, resolve_value,
 data_stale_since, acknowledged_at, revision`

func scanAlert(row pgx.CollectableRow) (AlertEvent, error) {
	event, err := pgx.RowToStructByPos[AlertEvent](row)
	event.TriggeredAt = event.TriggeredAt.UTC()
	event.TriggerEffectiveAt = event.TriggerEffectiveAt.UTC()
	for _, target := range []**time.Time{&event.ResolvedAt, &event.DataStaleSince, &event.AcknowledgedAt} {
		if *target != nil {
			at := (*target).UTC()
			*target = &at
		}
	}
	return event, err
}

func (s *Store) Alerts(ctx context.Context, q AlertQuery) ([]AlertEvent, error) {
	for _, bound := range []**time.Time{&q.From, &q.To} {
		if *bound != nil {
			at := ceilMicrosecond(**bound)
			*bound = &at
		}
	}
	if q.AfterAt != nil {
		// A cursor between two stored ticks comes after all events at the later tick.
		at := ceilMicrosecond(*q.AfterAt)
		if !at.Equal(*q.AfterAt) {
			q.AfterAt, q.AfterID = &at, 0
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT `+alertColumns+` FROM alert_events
 WHERE ($1 = 'all' OR state=$1) AND ($2 = '' OR node_id=$2) AND ($3::bigint IS NULL OR rule_id=$3)
   AND ($4::timestamptz IS NULL OR triggered_at >= $4) AND ($5::timestamptz IS NULL OR triggered_at < $5)
   AND ($6::timestamptz IS NULL OR (triggered_at, id) < ($6,$7))
 ORDER BY triggered_at DESC, id DESC LIMIT $8`,
		q.State, q.NodeID, q.RuleID, q.From, q.To, q.AfterAt, q.AfterID, q.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAlert)
}

func readAlert(ctx context.Context, q ruleReader, id int64) (AlertEvent, error) {
	rows, err := q.Query(ctx, `SELECT `+alertColumns+` FROM alert_events WHERE id=$1`, id)
	if err != nil {
		return AlertEvent{}, err
	}
	event, err := pgx.CollectOneRow(rows, scanAlert)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return event, err
}

func (s *Store) Alert(ctx context.Context, id int64) (AlertEvent, error) {
	return readAlert(ctx, s.pool, id)
}

type AlertEventDetail struct {
	AlertEvent
	Deliveries []NotificationDelivery `json:"deliveries"`
}

func (s *Store) AlertDetail(ctx context.Context, id int64) (AlertEventDetail, error) {
	var detail AlertEventDetail
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{
		IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		event, err := readAlert(ctx, tx, id)
		if err != nil {
			return err
		}
		detail.AlertEvent = event
		detail.Deliveries, err = readAlertDeliveries(ctx, tx, id)
		return err
	})
	return detail, err
}

func (s *Store) AcknowledgeAlert(ctx context.Context, id int64) (AlertEvent, error) {
	var event AlertEvent
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE alert_events SET acknowledged_at=now(), revision=revision+1
 WHERE id=$1 AND state='firing' AND acknowledged_at IS NULL`, id)
		if err != nil {
			return err
		}
		event, err = readAlert(ctx, tx, id)
		return err
	})
	return event, err
}

func (s *Store) QueueTelegramTest(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO notification_deliveries (channel, kind, status)
 VALUES ('telegram','test','pending')`)
	return err
}
