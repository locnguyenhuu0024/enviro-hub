package main

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/protocol"
)

const sensorID = "sim_sensor"

type Publish struct {
	Topic   string
	Payload []byte
	QoS     byte
	Retain  bool
}

type nodeState struct {
	id, mismatchID string
	metrics        []protocol.MetricType
	triggerAfter   int
	bootID         string
	bootCounter    uint32
	sequence       uint32
	bootTime       time.Time
	triggered      bool
	values         []float64
	pending        []Publish
}

type identity struct {
	Version int    `json:"schema_version"`
	NodeID  string `json:"node_id"`
}

type boot struct {
	identity
	BootID      string `json:"boot_id"`
	BootCounter uint32 `json:"boot_counter"`
}

type clock struct {
	Quality   string `json:"time_quality"`
	Timestamp string `json:"timestamp,omitempty"`
}

type metric struct {
	SensorID string `json:"sensor_id"`
	Type     string `json:"type"`
	Value    any    `json:"value"`
	Unit     string `json:"unit"`
	Quality  string `json:"quality"`
}

type health struct {
	RSSI     int    `json:"rssi"`
	Uptime   uint32 `json:"uptime_sec"`
	FreeHeap int    `json:"free_heap"`
}

type telemetry struct {
	boot
	clock
	Sequence uint32   `json:"sequence"`
	Metrics  []metric `json:"metrics"`
	Health   health   `json:"health"`
}

func (node *nodeState) startBoot(rng *rand.Rand, now time.Time) {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var id [8]byte
	for i := range id {
		id[i] = alphabet[rng.IntN(len(alphabet))]
	}
	if string(id[:]) == node.bootID {
		id[0] = alphabet[(strings.IndexByte(alphabet, id[0])+1)%len(alphabet)]
	}
	node.bootID, node.bootTime, node.sequence = string(id[:]), now, 0
}

func (node *nodeState) initialize(scenario string, rng *rand.Rand, now time.Time) {
	node.bootCounter = 1
	if scenario == "boot_regression" {
		node.bootCounter = 2
	}
	node.startBoot(rng, now)
	node.values = make([]float64, len(node.metrics))
	for i, definition := range node.metrics {
		minimum, maximum := metricBounds(definition)
		node.values[i] = minimum + rng.Float64()*(maximum-minimum)
	}
}

func metricBounds(definition protocol.MetricType) (float64, float64) {
	minimum, maximum := 0.0, 100.0
	if definition.MinValue != nil {
		minimum = *definition.MinValue
	}
	if definition.MaxValue != nil {
		maximum = *definition.MaxValue
	}
	return minimum, maximum
}

func (node *nodeState) bootFields() boot {
	return boot{identity{1, node.id}, node.bootID, node.bootCounter}
}

func topic(nodeID, kind string) string {
	return "env/v1/nodes/" + nodeID + "/" + kind
}

func message(nodeID, kind string, body any, qos byte, retain bool) Publish {
	payload, err := json.Marshal(body)
	if err != nil {
		panic(err) // Simulator payloads contain only JSON types and finite registry values.
	}
	return Publish{topic(nodeID, kind), payload, qos, retain}
}

func (node *nodeState) status(state string) Publish {
	return message(node.id, protocol.KindStatus, struct {
		identity
		State string `json:"state"`
	}{identity{1, node.id}, state}, 1, true)
}

func (node *nodeState) metadata(interval time.Duration) Publish {
	type sensor struct {
		ID      string   `json:"id"`
		Driver  string   `json:"driver"`
		Metrics []string `json:"metrics"`
	}
	keys := make([]string, 0, len(node.metrics))
	for _, definition := range node.metrics {
		keys = append(keys, definition.Key)
	}
	return message(node.id, protocol.KindMetadata, struct {
		boot
		Hardware     string   `json:"hardware"`
		Firmware     string   `json:"firmware_version"`
		Capabilities []string `json:"capabilities"`
		Interval     int      `json:"sample_interval_sec"`
		Sensors      []sensor `json:"sensors"`
	}{node.bootFields(), "sim", "1.0", []string{"telemetry"}, int((interval + time.Second - 1) / time.Second), []sensor{{sensorID, "sim", keys}}}, 1, true)
}

// Generate advances one sample tick with explicit per-node state, random source and time.
func Generate(scenario string, node *nodeState, rng *rand.Rand, now time.Time) []Publish {
	if node.bootID == "" {
		node.initialize(scenario, rng, now)
	}
	if !node.triggered && node.sequence == uint32(node.triggerAfter) {
		switch scenario {
		case "reboot":
			node.bootCounter++
			node.triggered = true
			node.startBoot(rng, now)
		case "boot_regression":
			node.bootCounter--
			node.triggered = true
			node.startBoot(rng, now)
		}
	}

	sampleClock := clock{"synced", now.UTC().Format(time.RFC3339Nano)}
	if scenario == "unsynced_clock" {
		sampleClock = clock{Quality: "unsynced"}
	}
	uptime := uint32(max(0, now.Sub(node.bootTime)/time.Second))
	body := telemetry{
		boot: node.bootFields(), clock: sampleClock, Sequence: node.sequence,
		Metrics: make([]metric, 0, len(node.metrics)),
		Health:  health{-40 - rng.IntN(51), uptime, 65536},
	}
	node.sequence++
	for i, definition := range node.metrics {
		var value any
		if definition.DataType == "boolean" {
			value = rng.IntN(2) == 1
		} else {
			minimum, maximum := metricBounds(definition)
			step := (rng.Float64() - 0.5) * (maximum - minimum) / 10
			node.values[i] = math.Max(minimum, math.Min(maximum, node.values[i]+step))
			value = node.values[i]
		}
		body.Metrics = append(body.Metrics, metric{sensorID, definition.Key, value, definition.CanonicalUnit, "good"})
	}
	if scenario == "sensor_error" && node.sequence%3 == 0 {
		body.Metrics[0].Quality, body.Metrics[0].Value = "sensor_error", nil
	}
	heartbeat := message(node.id, protocol.KindHeartbeat, struct {
		boot
		clock
		Uptime uint32 `json:"uptime_sec"`
	}{node.bootFields(), sampleClock, uptime}, 0, false)

	target := node.id
	if scenario == "topic_mismatch" {
		target = node.mismatchID
	}
	msg := message(target, protocol.KindTelemetry, body, 1, false)
	switch scenario {
	case "malformed":
		msg.Payload = []byte("{")
	case "oversize":
		// Keep the JSON valid while crossing the backend cap and staying below the broker cap.
		msg.Payload = append(msg.Payload[:len(msg.Payload)-1], []byte(`,"padding":"`+strings.Repeat("x", 8192)+`"}`)...)
	case "duplicate":
		return []Publish{heartbeat, msg, msg}
	case "out_of_order":
		if len(node.pending) != 0 {
			delayed := node.pending[0]
			node.pending = nil
			return []Publish{heartbeat, msg, delayed}
		}
		if node.sequence%5 == 0 {
			node.pending = []Publish{msg}
			return []Publish{heartbeat}
		}
	case "burst_replay":
		node.pending = append(node.pending, msg)
		if len(node.pending) < 10 {
			return []Publish{heartbeat}
		}
		batch := append([]Publish{heartbeat}, node.pending...)
		node.pending = nil
		return batch
	}
	return []Publish{heartbeat, msg}
}
