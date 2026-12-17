package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	shared "github.com/locnguyenhuu0024/enviro-hub/protocol"
)

const (
	Telemetry   = shared.KindTelemetry
	Heartbeat   = shared.KindHeartbeat
	Status      = shared.KindStatus
	Metadata    = shared.KindMetadata
	TopicFilter = "env/v1/nodes/+/+"
	NodeSensor  = "_node"
)

var nodeIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,62}$`)

func ValidNodeID(id string) bool {
	return nodeIDPattern.MatchString(id) && !strings.HasPrefix(id, "svc-")
}

func ParseTopic(topic string) (nodeID, kind string, err error) {
	parts := strings.Split(topic, "/")
	if len(parts) < 5 || parts[0] != "env" || parts[1] != "v1" || parts[2] != "nodes" || !ValidNodeID(parts[3]) {
		return "", "", errors.New("invalid node topic")
	}
	for _, level := range parts[4:] {
		if level == "" || strings.ContainsAny(level, "+#\x00") {
			return "", "", errors.New("invalid topic suffix")
		}
	}
	return parts[3], strings.Join(parts[4:], "/"), nil
}

type Message struct {
	NodeID          string      `json:"node_id"`
	BootID          string      `json:"boot_id"`
	BootCounter     json.Number `json:"boot_counter"`
	Sequence        json.Number `json:"sequence"`
	TimeQuality     string      `json:"time_quality"`
	Timestamp       *time.Time  `json:"timestamp"`
	Metrics         []Metric    `json:"metrics"`
	Health          Health      `json:"health"`
	State           string      `json:"state"`
	Hardware        string      `json:"hardware"`
	FirmwareVersion string      `json:"firmware_version"`
	Capabilities    []string    `json:"capabilities"`
	Interval        json.Number `json:"sample_interval_sec"`
	Sensors         []Sensor    `json:"sensors"`
}

type Metric struct {
	SensorID string `json:"sensor_id"`
	Type     string `json:"type"`
	Unit     string `json:"unit"`
	Quality  string `json:"quality"`
	Value    any    `json:"value"`
}

type Health struct {
	RSSI     json.Number `json:"rssi"`
	Uptime   json.Number `json:"uptime_sec"`
	FreeHeap json.Number `json:"free_heap"`
}

type Sensor struct {
	ID     string `json:"id"`
	Driver string `json:"driver"`
}

func Decode(kind string, payload []byte) (Message, error) {
	if err := shared.Validate(kind, payload); err != nil {
		return Message{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	var message Message
	err := dec.Decode(&message)
	return message, err
}

// Integer converts a schema-validated integer bounded to the uint32 range or narrower.
func Integer(number json.Number) int64 {
	value, _ := number.Float64()
	return int64(value)
}
