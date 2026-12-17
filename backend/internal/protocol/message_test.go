package protocol

import "testing"

func TestParseTopic(t *testing.T) {
	tests := []struct{ topic, node, kind string }{
		{"env/v1/nodes/node-a/telemetry", "node-a", "telemetry"},
		{"env/v1/nodes/node-a/config/set", "node-a", "config/set"},
		{"env/v1/nodes/node-a/events", "node-a", "events"},
		{"env/v1/nodes/node-a/future/v2", "node-a", "future/v2"},
		{"env/v1/nodes/svc-backend/telemetry", "", ""},
		{"env/v1/nodes//telemetry", "", ""},
		{"env/v1/nodes/node-a", "", ""},
		{"env/v1/nodes/node-a/", "", ""},
		{"env/v1/nodes/node-a/#", "", ""},
		{"env/v2/nodes/node-a/telemetry", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.topic, func(t *testing.T) {
			node, kind, err := ParseTopic(tc.topic)
			if node != tc.node || kind != tc.kind || (err != nil) != (tc.node == "") {
				t.Errorf("got %q, %q, %v", node, kind, err)
			}
		})
	}
}
