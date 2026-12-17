package main

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/protocol"
)

var testTime = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func testNode() *nodeState {
	return &nodeState{
		id: "sim-001", mismatchID: "sim-002", triggerAfter: 10,
		metrics: []protocol.MetricType{{Key: "temperature", CanonicalUnit: "Cel", DataType: "numeric"}},
	}
}

func TestInvalidScenarios(t *testing.T) {
	for _, name := range []string{"malformed", "oversize", "topic_mismatch"} {
		t.Run(name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(1, 2))
			node := testNode()
			var messages []Publish
			for _, msg := range Generate(name, node, rng, testTime) {
				if strings.HasSuffix(msg.Topic, "/telemetry") {
					messages = append(messages, msg)
				}
			}
			if len(messages) != 1 {
				t.Fatalf("got %d telemetry messages, want 1", len(messages))
			}
			msg := messages[0]
			err := protocol.Validate(protocol.KindTelemetry, msg.Payload)
			switch name {
			case "malformed":
				if err == nil {
					t.Fatal("malformed telemetry passed schema validation")
				}
			case "oversize":
				if !json.Valid(msg.Payload) || len(msg.Payload) <= 8192 {
					t.Fatalf("expected well-formed JSON larger than 8192 bytes, got %d bytes", len(msg.Payload))
				}
			case "topic_mismatch":
				var body struct {
					NodeID string `json:"node_id"`
				}
				if err != nil || json.Unmarshal(msg.Payload, &body) != nil {
					t.Fatalf("expected a valid payload, got %v", err)
				}
				if body.NodeID != "sim-001" || msg.Topic != "env/v1/nodes/sim-002/telemetry" {
					t.Fatalf("expected sim-001 payload on sim-002 topic, got %q on %q", body.NodeID, msg.Topic)
				}
			}
		})
	}
}

func TestValidScenarios(t *testing.T) {
	inOrder := []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	for _, tc := range []struct {
		name      string
		sequences []uint32
	}{
		{"normal", inOrder},
		{"duplicate", []uint32{0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11}},
		{"out_of_order", []uint32{0, 1, 2, 3, 5, 4, 6, 7, 8, 10, 9, 11}},
		{"reboot", []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 0, 1}},
		{"unsynced_clock", inOrder},
		{"sensor_error", inOrder},
		{"burst_replay", inOrder[:10]},
		{"boot_regression", []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 0, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(1, 2))
			node := testNode()
			var sequences []uint32
			var firstBoot, secondBoot string
			for tick := range inOrder {
				now := testTime.Add(time.Duration(tick) * time.Second)
				messages := Generate(tc.name, node, rng, now)
				if len(messages) == 0 {
					t.Fatalf("tick %d missing heartbeat", tick)
				}
				validatePublish(t, messages[0], "heartbeat", 0, false)
				if tc.name == "burst_replay" && (tick == 9 && len(messages) != 11 || tick != 9 && len(messages) != 1) {
					t.Fatalf("tick %d got %d publishes", tick, len(messages))
				}
				if tc.name == "duplicate" && (len(messages) != 3 ||
					messages[1].Topic != messages[2].Topic || !bytes.Equal(messages[1].Payload, messages[2].Payload)) {
					t.Fatalf("tick %d missing identical duplicate", tick)
				}
				for _, msg := range messages[1:] {
					validatePublish(t, msg, "telemetry", 1, false)
					var sample telemetry
					if err := json.Unmarshal(msg.Payload, &sample); err != nil {
						t.Fatal(err)
					}
					sequences = append(sequences, sample.Sequence)
					if sample.NodeID != node.id || len(sample.BootID) != 8 || len(sample.Metrics) != 1 ||
						sample.Metrics[0].SensorID != sensorID || sample.Metrics[0].Type != "temperature" ||
						sample.Metrics[0].Unit != "Cel" || sample.Health.RSSI < -90 || sample.Health.RSSI > -40 {
						t.Fatalf("unexpected telemetry fields: %+v", sample)
					}
					if tc.name == "unsynced_clock" && (sample.Quality != "unsynced" || sample.Timestamp != "") {
						t.Fatal("expected an unsynced sample with no timestamp")
					}
					wantError := tc.name == "sensor_error" && (sample.Sequence+1)%3 == 0
					gotError := sample.Metrics[0].Quality == "sensor_error" && sample.Metrics[0].Value == nil
					if gotError != wantError {
						t.Fatalf("sequence %d sensor error = %t, want %t", sample.Sequence, gotError, wantError)
					}
					if firstBoot == "" {
						firstBoot = sample.BootID
					}
					counter := uint32(1)
					if tc.name == "boot_regression" {
						counter = 2
					}
					wantBoot := firstBoot
					if tick >= 10 && (tc.name == "reboot" || tc.name == "boot_regression") {
						counter = 3 - counter
						if secondBoot == "" {
							secondBoot = sample.BootID
						}
						if secondBoot == firstBoot {
							t.Fatal("expected a fresh boot ID")
						}
						wantBoot = secondBoot
					}
					if sample.BootID != wantBoot || sample.BootCounter != counter {
						t.Fatalf("tick %d got unexpected boot ID or counter %d", tick, sample.BootCounter)
					}
				}
			}
			if !slices.Equal(sequences, tc.sequences) {
				t.Fatalf("got sequences %v, want %v", sequences, tc.sequences)
			}
		})
	}
}

func TestConnectionPayloads(t *testing.T) {
	node := testNode()
	node.initialize("normal", rand.New(rand.NewPCG(1, 2)), testTime)
	validatePublish(t, node.metadata(10*time.Second), "metadata", 1, true)
	validatePublish(t, node.status("online"), "status", 1, true)
	will := node.status("offline")
	validatePublish(t, will, "status", 1, true)
	if string(will.Payload) != `{"schema_version":1,"node_id":"sim-001","state":"offline"}` {
		t.Fatalf("unexpected last will payload %s", will.Payload)
	}
}

func validatePublish(t *testing.T, msg Publish, kind string, qos byte, retain bool) {
	t.Helper()
	if msg.Topic != "env/v1/nodes/sim-001/"+kind || msg.QoS != qos || msg.Retain != retain {
		t.Fatalf("unexpected %s publish envelope: %q, QoS %d, retain %t", kind, msg.Topic, msg.QoS, msg.Retain)
	}
	if err := protocol.Validate(kind, msg.Payload); err != nil {
		t.Fatalf("%s schema: %v", kind, err)
	}
}
