package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	TelegramMaxAttempts = 10
	TelegramMaxAge      = 24 * time.Hour
	telegramLease       = 30 * time.Second
)

type NotificationDelivery struct {
	Channel       string     `json:"channel"`
	Kind          string     `json:"kind"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	LastError     *string    `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	SentAt        *time.Time `json:"sent_at"`
}

func readAlertDeliveries(ctx context.Context, q ruleReader, id int64) ([]NotificationDelivery, error) {
	rows, err := q.Query(ctx, `SELECT channel, kind, status, attempts, last_error, created_at, next_attempt_at, sent_at
 FROM notification_deliveries WHERE alert_event_id=$1 ORDER BY created_at, id`, id)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]NotificationDelivery{}, rows, func(row pgx.CollectableRow) (NotificationDelivery, error) {
		delivery, err := pgx.RowToStructByPos[NotificationDelivery](row)
		delivery.CreatedAt = delivery.CreatedAt.UTC()
		for _, target := range []**time.Time{&delivery.NextAttemptAt, &delivery.SentAt} {
			if *target != nil {
				at := (*target).UTC()
				*target = &at
			}
		}
		return delivery, err
	})
}

type TelegramDelivery struct {
	ID         int64
	Kind       string
	Status     string
	Attempts   int
	CreatedAt  time.Time
	Event      *AlertEvent
	RuleName   string
	Condition  AlertCondition
	Recovery   AlertCondition
	FireStart  *time.Time
	StaleAt    *time.Time
	StaleValue *float64
}

func (s *Store) ClaimTelegramDelivery(ctx context.Context, now time.Time, configured bool) (*TelegramDelivery, error) {
	if !configured {
		_, err := s.pool.Exec(ctx, `UPDATE notification_deliveries SET status='suppressed', last_error='not_configured'
 WHERE channel='telegram' AND (status='pending' OR (status='sending' AND next_attempt_at<=$1))`, now)
		return nil, err
	}
	var delivery *TelegramDelivery
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var eventID *int64
		var claimed TelegramDelivery
		// Commit the lease before network I/O. An expired claim is eligible after a crash.
		err := tx.QueryRow(ctx, `WITH candidate AS (
 SELECT id, (attempts >= $3 OR created_at <= $4) AS expired FROM notification_deliveries
 WHERE channel='telegram' AND status IN ('pending','sending') AND next_attempt_at<=$1
 ORDER BY next_attempt_at, id LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE notification_deliveries d SET
  status=CASE WHEN c.expired THEN 'failed' ELSE 'sending' END,
  attempts=CASE WHEN c.expired THEN d.attempts ELSE d.attempts+1 END,
  next_attempt_at=CASE WHEN c.expired THEN d.next_attempt_at ELSE $2 END,
  last_error=CASE WHEN c.expired THEN COALESCE(d.last_error,'timeout') ELSE d.last_error END
 FROM candidate c WHERE d.id=c.id RETURNING d.id,d.alert_event_id,d.kind,d.status,d.attempts,d.created_at`,
			now, now.Add(telegramLease), TelegramMaxAttempts, now.Add(-TelegramMaxAge)).
			Scan(&claimed.ID, &eventID, &claimed.Kind, &claimed.Status, &claimed.Attempts, &claimed.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		delivery = &claimed
		if eventID == nil || delivery.Status != "sending" {
			return nil
		}
		event, err := readAlert(ctx, tx, *eventID)
		if err != nil {
			return err
		}
		var snapshot struct {
			Name string `json:"name"`
			AlertCondition
			Recovery AlertCondition    `json:"recovery"`
			Telegram telegramEventData `json:"_telegram"`
		}
		if err := tx.QueryRow(ctx, `SELECT rule_snapshot FROM alert_events WHERE id=$1`, *eventID).Scan(&snapshot); err != nil {
			return err
		}
		if snapshot.Telegram.Recovery != nil {
			snapshot.Recovery = *snapshot.Telegram.Recovery
		}
		delivery.Event = &event
		delivery.RuleName, delivery.Condition, delivery.Recovery = snapshot.Name, snapshot.AlertCondition, snapshot.Recovery
		delivery.FireStart, delivery.StaleAt, delivery.StaleValue = snapshot.Telegram.FireStart, snapshot.Telegram.StaleAt, snapshot.Telegram.StaleValue
		return nil
	})
	return delivery, err
}

type TelegramDeliveryResult struct {
	Status        string
	Code          string
	NextAttemptAt time.Time
	SentAt        *time.Time
}

func (s *Store) FinishTelegramDelivery(ctx context.Context, delivery TelegramDelivery, result TelegramDeliveryResult) error {
	// Attempts fence an expired worker from overwriting a reclaimed delivery.
	_, err := s.pool.Exec(ctx, `UPDATE notification_deliveries SET status=$3,last_error=NULLIF($4,''),
 next_attempt_at=$5,sent_at=$6 WHERE id=$1 AND status='sending' AND attempts=$2`,
		delivery.ID, delivery.Attempts, result.Status, result.Code, result.NextAttemptAt, result.SentAt)
	return err
}
