package telegram

import (
	"context"
	"log/slog"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/config"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type outbox interface {
	ClaimTelegramDelivery(context.Context, time.Time, bool) (*store.TelegramDelivery, error)
	FinishTelegramDelivery(context.Context, store.TelegramDelivery, store.TelegramDeliveryResult) error
}

type Worker struct {
	outbox     outbox
	sender     sender
	configured bool
	wake       chan struct{}
	now        func() time.Time
}

func New(s outbox, cfg config.Telegram, log *slog.Logger) *Worker {
	return &Worker{outbox: s, sender: newSender(cfg, log), configured: cfg.Configured(), wake: make(chan struct{}, 1), now: time.Now}
}

func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	w.drain(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			w.drain(ctx)
		case <-w.wake:
			w.drain(ctx)
		}
	}
}

func (w *Worker) drain(ctx context.Context) {
	for ctx.Err() == nil {
		row, err := w.outbox.ClaimTelegramDelivery(ctx, w.now().UTC(), w.configured)
		if err != nil {
			w.logDatabaseError(ctx)
			return
		}
		if row == nil {
			return
		}
		if row.Status != "sending" {
			continue
		}
		result := sendResult{code: "invalid_payload", permanent: true}
		if text := message(*row); text != "" {
			result = w.sender.send(ctx, text)
		}
		if ctx.Err() != nil {
			return
		}
		if err := w.outbox.FinishTelegramDelivery(ctx, *row, deliveryResult(*row, result, w.now().UTC())); err != nil {
			w.logDatabaseError(ctx)
			return
		}
	}
}

func deliveryResult(row store.TelegramDelivery, result sendResult, now time.Time) store.TelegramDeliveryResult {
	update := store.TelegramDeliveryResult{Status: "sent", NextAttemptAt: now, SentAt: &now}
	if result.code == "" {
		return update
	}
	update.Status, update.Code, update.SentAt = "failed", result.code, nil
	expiresAt := row.CreatedAt.Add(store.TelegramMaxAge)
	if result.permanent || row.Attempts >= store.TelegramMaxAttempts || !now.Before(expiresAt) {
		return update
	}
	update.Status = "pending"
	update.NextAttemptAt = now.Add(retryDelay(result, row.Attempts))
	if update.NextAttemptAt.After(expiresAt) {
		update.NextAttemptAt = expiresAt
	}
	return update
}

func (w *Worker) logDatabaseError(ctx context.Context) {
	if ctx.Err() == nil {
		w.sender.log.ErrorContext(ctx, "Telegram outbox failed", "code", "database")
	}
}
