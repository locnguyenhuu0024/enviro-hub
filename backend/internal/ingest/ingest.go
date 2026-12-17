package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type Reason string

const (
	PayloadTooLarge       Reason = "payload_too_large"
	BadTopic              Reason = "bad_topic"
	SchemaInvalid         Reason = "schema_invalid"
	NodeMismatch          Reason = "node_mismatch"
	UnknownNode           Reason = "unknown_node"
	NodeDisabled          Reason = "node_disabled"
	UnknownMetric         Reason = "unknown_metric"
	UnitMismatch          Reason = "unit_mismatch"
	ValueTypeMismatch     Reason = "value_type_mismatch"
	DuplicateMetric       Reason = "duplicate_metric"
	ReservedSensor        Reason = "reserved_sensor"
	FutureTimestamp       Reason = "future_timestamp"
	DuplicateMessage      Reason = "duplicate_message"
	StoreError            Reason = "store_error"
	Accepted              Reason = "accepted"
	BootCounterRegression Reason = "boot_counter_regression"
)

type Stats struct{ counters sync.Map }

func (s *Stats) Inc(key string) {
	if counter, ok := s.counters.Load(key); ok {
		counter.(*atomic.Uint64).Add(1)
		return
	}
	counter, _ := s.counters.LoadOrStore(key, new(atomic.Uint64))
	counter.(*atomic.Uint64).Add(1)
}

func (s *Stats) Snapshot() map[string]uint64 {
	snapshot := make(map[string]uint64)
	s.counters.Range(func(key, value any) bool {
		snapshot[key.(string)] = value.(*atomic.Uint64).Load()
		return true
	})
	return snapshot
}

type persistence interface {
	CheckNode(ctx context.Context, nodeID string) error
	Ingest(ctx context.Context, msg store.Telemetry) (store.IngestResult, error)
	ApplyNodeMessage(ctx context.Context, kind string, msg protocol.Message, receivedAt time.Time) error
}

type Handler struct {
	// OnCommitted runs after successful telemetry persistence. It must return without blocking.
	OnCommitted func(nodeID string, r store.IngestResult)

	store   persistence
	log     *slog.Logger
	stats   *Stats
	now     func() time.Time
	metrics registry.Metrics
}

func New(s persistence, stats *Stats, logger *slog.Logger) (*Handler, error) {
	metrics, err := registry.LoadMetrics()
	if err != nil {
		return nil, err
	}
	return &Handler{store: s, log: logger, stats: stats, now: time.Now, metrics: metrics}, nil
}

// HandleMessage returns an error only when persistence fails and MQTT should withhold the ack.
func (h *Handler) HandleMessage(ctx context.Context, topic string, payload []byte) error {
	if len(payload) > 8192 {
		return h.reject(ctx, PayloadTooLarge, "", "")
	}
	nodeID, kind, err := protocol.ParseTopic(topic)
	if err != nil {
		return h.reject(ctx, BadTopic, "", "")
	}
	switch kind {
	case protocol.Telemetry, protocol.Heartbeat, protocol.Status, protocol.Metadata:
	default:
		h.log.DebugContext(ctx, "mqtt topic ignored", "node_id", nodeID)
		return nil
	}

	now := h.now().UTC()
	msg, err := protocol.Decode(kind, payload)
	if err != nil {
		return h.reject(ctx, SchemaInvalid, nodeID, kind)
	}
	if msg.NodeID != nodeID {
		return h.reject(ctx, NodeMismatch, nodeID, kind)
	}
	if err := h.store.CheckNode(ctx, nodeID); err != nil {
		return h.storeOutcome(ctx, nodeID, kind, err)
	}
	if msg.Timestamp != nil && msg.Timestamp.After(now.Add(5*time.Minute)) {
		return h.reject(ctx, FutureTimestamp, nodeID, kind)
	}
	if kind != protocol.Telemetry {
		return h.storeOutcome(ctx, nodeID, kind, h.store.ApplyNodeMessage(ctx, kind, msg, now))
	}

	measurements, reason := h.measurements(msg)
	if reason != "" {
		return h.reject(ctx, reason, nodeID, kind)
	}
	bootCounter := protocol.Integer(msg.BootCounter)
	result, err := h.store.Ingest(ctx, store.Telemetry{
		NodeID: nodeID, BootID: msg.BootID, BootCounter: bootCounter, Sequence: protocol.Integer(msg.Sequence),
		TimeQuality: msg.TimeQuality, MeasuredAt: msg.Timestamp, ReceivedAt: now, Measurements: measurements,
	})
	if err == nil && h.OnCommitted != nil {
		h.OnCommitted(nodeID, result)
	}
	if err == nil && result.Regression {
		h.stats.Inc(string(BootCounterRegression))
		h.log.WarnContext(ctx, "boot counter regression", "node_id", nodeID, "boot_counter", bootCounter)
	}
	return h.storeOutcome(ctx, nodeID, kind, err)
}

func (h *Handler) reject(ctx context.Context, reason Reason, nodeID, kind string) error {
	h.stats.Inc(string(reason))
	h.log.WarnContext(ctx, "mqtt message rejected", "reason", reason, "node_id", nodeID, "kind", kind)
	return nil
}

func (h *Handler) storeOutcome(ctx context.Context, nodeID, kind string, err error) error {
	switch {
	case err == nil:
		h.stats.Inc(string(Accepted))
	case errors.Is(err, store.ErrUnknownNode):
		return h.reject(ctx, UnknownNode, nodeID, kind)
	case errors.Is(err, store.ErrNodeDisabled):
		return h.reject(ctx, NodeDisabled, nodeID, kind)
	case errors.Is(err, store.ErrDuplicate):
		h.stats.Inc(string(DuplicateMessage))
		h.log.DebugContext(ctx, "duplicate mqtt message", "node_id", nodeID, "kind", kind)
	default:
		h.stats.Inc(string(StoreError))
		h.log.ErrorContext(ctx, "mqtt persistence failed", "node_id", nodeID, "kind", kind)
		return err
	}
	return nil
}

func (h *Handler) measurements(msg protocol.Message) ([]store.Measurement, Reason) {
	result := make([]store.Measurement, 0, len(msg.Metrics)+3)
	seen := make(map[[2]string]struct{}, len(msg.Metrics))
	for _, metric := range msg.Metrics {
		def, ok := h.metrics[metric.Type]
		if !ok {
			return nil, UnknownMetric
		}
		if def.CanonicalUnit != metric.Unit {
			return nil, UnitMismatch
		}
		value, ok := typedValue(metric.Value, def.DataType)
		if !ok {
			return nil, ValueTypeMismatch
		}
		pair := [2]string{metric.SensorID, metric.Type}
		if _, ok := seen[pair]; ok {
			return nil, DuplicateMetric
		}
		seen[pair] = struct{}{}
		if metric.SensorID == protocol.NodeSensor {
			return nil, ReservedSensor
		}
		result = append(result, store.Measurement{SensorKey: metric.SensorID, DriverType: "unknown",
			MetricKey: metric.Type, Quality: metric.Quality, Value: value})
	}
	for _, health := range []struct {
		key   string
		value json.Number
	}{{"rssi", msg.Health.RSSI}, {"uptime", msg.Health.Uptime}, {"free_heap", msg.Health.FreeHeap}} {
		if health.value != "" {
			result = append(result, store.Measurement{SensorKey: protocol.NodeSensor, DriverType: "firmware",
				MetricKey: health.key, Quality: "good", Value: float64(protocol.Integer(health.value))})
		}
	}
	return result, ""
}

func typedValue(value any, dataType string) (any, bool) {
	switch value := value.(type) {
	case nil:
		return nil, true
	case json.Number:
		number, err := value.Float64()
		return number, dataType == "numeric" && err == nil && !math.IsNaN(number) && !math.IsInf(number, 0)
	case bool:
		return value, dataType == "boolean"
	case string:
		return value, dataType == "text"
	default:
		return nil, false
	}
}
