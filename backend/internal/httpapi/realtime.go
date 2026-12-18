package httpapi

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/liveness"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/realtime"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type liveStore interface {
	Latest(context.Context, string) ([]store.Reading, error)
	ListDevices(context.Context) ([]store.Device, error)
}

type measurementSeries struct{ node, sensor, metric string }

// MeasurementPublisher coalesces the series from committed ingest. Its
// worker reads latest outside the ingest path and reuses the REST projection.
type MeasurementPublisher struct {
	store   liveStore
	hub     *realtime.Hub
	logger  *slog.Logger
	mu      sync.Mutex
	pending map[measurementSeries]struct{}
	wake    chan struct{}
}

func NewMeasurementPublisher(s liveStore, hub *realtime.Hub, logger *slog.Logger) *MeasurementPublisher {
	return &MeasurementPublisher{store: s, hub: hub, logger: logger, pending: make(map[measurementSeries]struct{}), wake: make(chan struct{}, 1)}
}

func (p *MeasurementPublisher) Committed(node string, result store.IngestResult) {
	if len(result.LatestAdvanced) == 0 {
		return
	}
	const maxPendingSeries = 4096
	p.mu.Lock()
	for _, key := range result.LatestAdvanced {
		if len(p.pending) == maxPendingSeries {
			break
		}
		p.pending[measurementSeries{node, key.SensorKey, key.Metric}] = struct{}{}
	}
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *MeasurementPublisher) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
			p.publishPending(ctx)
		}
	}
}

func (p *MeasurementPublisher) publishPending(ctx context.Context) {
	p.mu.Lock()
	pending := p.pending
	p.pending = make(map[measurementSeries]struct{})
	p.mu.Unlock()
	nodes := make(map[string]struct{})
	for key := range pending {
		nodes[key.node] = struct{}{}
	}
	for node := range nodes {
		rows, err := p.store.Latest(ctx, node)
		if err != nil {
			if ctx.Err() == nil {
				p.logger.ErrorContext(ctx, "realtime latest read failed", "node_id", node)
			}
			continue
		}
		for _, row := range rows {
			if _, ok := pending[measurementSeries{node, row.SensorID, row.Metric}]; !ok {
				continue
			}
			effective := row.ReceivedAt
			if row.MeasuredAt != nil {
				effective = *row.MeasuredAt
			}
			p.hub.Broadcast("measurement", struct {
				latestItem
				NodeID      string    `json:"node_id"`
				EffectiveAt time.Time `json:"effective_at"`
			}{latestItem{responseReading(row), row.Metric}, node, effective.UTC()})
		}
	}
}

type livenessUpdate struct {
	NodeID     string         `json:"node_id"`
	State      liveness.State `json:"state"`
	LastSeenAt *time.Time     `json:"last_seen_at"`
}

func WatchLiveness(ctx context.Context, s liveStore, hub *realtime.Hub, logger *slog.Logger) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	var states map[string]liveness.State
	for {
		devices, err := s.ListDevices(ctx)
		if err == nil {
			states = publishLiveness(hub, devices, states, time.Now())
		} else if ctx.Err() == nil {
			logger.ErrorContext(ctx, "realtime liveness read failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func publishLiveness(hub *realtime.Hub, devices []store.Device, previous map[string]liveness.State, now time.Time) map[string]liveness.State {
	current := make(map[string]liveness.State, len(devices))
	for _, device := range devices {
		live := summarizeDevice(device, now).Liveness
		current[device.ID] = live.State
		if previous[device.ID] != live.State {
			hub.Broadcast("liveness", livenessUpdate{device.ID, live.State, live.LastSeenAt})
		}
	}
	return current
}

type alertUpdate struct {
	Transition string           `json:"transition"`
	Event      store.AlertEvent `json:"event"`
}

func BroadcastAlertTransition(hub *realtime.Hub, change store.AlertTransition) {
	if change.Event != nil {
		hub.Broadcast("alert", alertUpdate{change.Kind, *change.Event})
	}
	if change.State != nil {
		hub.Broadcast("alert_state", struct {
			RuleID   int64     `json:"rule_id"`
			SensorID string    `json:"sensor_id"`
			State    string    `json:"state"`
			Since    time.Time `json:"since"`
		}{change.RuleID, change.State.SensorID, change.State.State, change.State.Since.UTC()})
	}
}

func (a api) broadcastRule(change string, id int64, version int) {
	if a.system.Hub != nil {
		a.system.Hub.Broadcast("rule", struct {
			Change  string `json:"change"`
			RuleID  int64  `json:"rule_id"`
			Version int    `json:"version"`
		}{change, id, version})
	}
}
