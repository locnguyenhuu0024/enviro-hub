package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type contractStore struct{}

func (contractStore) ListDevices(context.Context) ([]store.Device, error) {
	return []store.Device{{ID: "node-a", SampleIntervalSec: 60}}, nil
}

func (contractStore) GetDevice(_ context.Context, id string) (store.Device, error) {
	if id != "node-a" {
		return store.Device{}, store.ErrUnknownNode
	}
	return store.Device{ID: id, SampleIntervalSec: 60, CreatedAt: time.Now()}, nil
}

func (contractStore) ListDeviceSensors(context.Context, string) ([]store.DeviceSensor, error) {
	return []store.DeviceSensor{{ID: "sensor-a", Driver: "unknown"}}, nil
}

func (contractStore) Latest(context.Context, string) ([]store.Reading, error) {
	return []store.Reading{contractReading()}, nil
}

func (contractStore) History(context.Context, store.HistoryQuery) ([]store.HistoryReading, error) {
	row := contractReading()
	return []store.HistoryReading{{Reading: row, EffectiveAt: row.ReceivedAt, ID: 1}}, nil
}

func contractReading() store.Reading {
	value := 21.5
	return store.Reading{SensorID: "sensor-a", Metric: "temperature", Unit: "Cel", Quality: "good",
		TimeQuality: "unsynced", ReceivedAt: time.Now(), ValueNum: &value}
}

func TestOpenAPIResponses(t *testing.T) {
	spec, err := openapi3.NewLoader().LoadFromFile(filepath.Join("..", "..", "..", "protocol", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dbErr := error(nil)
	mqttOpen := true
	handler := New(testToken, contractStore{}, registry.Metrics{"temperature": {}},
		func(context.Context) error { return dbErr }, func() bool { return mqttOpen })
	const collection = "/api/v1/devices"
	const device = collection + "/{id}"
	const node = collection + "/node-a"
	const missing = collection + "/node-z"
	const metric = "?metric=temperature"
	const auth = "Bearer " + testToken
	for _, tc := range []struct {
		path, target, auth string
		status             int
	}{
		{collection, collection, auth, 200},
		{collection, collection + "?status=unknown", auth, 400},
		{collection, collection, "", 401},
		{device, node, auth, 200},
		{device, missing, auth, 404},
		{device + "/latest", node + "/latest", auth, 200},
		{device + "/latest", missing + "/latest", auth, 404},
		{device + "/history", node + "/history" + metric, auth, 200},
		{device + "/history", missing + "/history" + metric, auth, 404},
		{"/healthz", "/healthz", "", 200},
		{"/healthz", "/healthz/unknown", "", 404},
		{"/readyz", "/readyz", "", 200},
		{"/readyz", "/readyz", "", 503},
		{"", "/unknown", "", 404},
	} {
		t.Run(tc.target+"/"+strconv.Itoa(tc.status), func(t *testing.T) {
			dbErr, mqttOpen = nil, true
			if tc.status == 503 {
				mqttOpen = false
			}
			res := request(handler, tc.target, tc.auth)
			if res.Code != tc.status {
				t.Fatalf("HTTP %d, want %d: %s", res.Code, tc.status, res.Body)
			}
			contentType := res.Header().Get("Content-Type")
			schema := spec.Components.Schemas["Problem"]
			if tc.path != "" && tc.target != "/healthz/unknown" {
				response := spec.Paths.Find(tc.path).Get.Responses.Status(tc.status)
				if response == nil || response.Value.Content[contentType] == nil {
					t.Fatalf("HTTP %d and content type %q are undocumented", tc.status, contentType)
				}
				schema = response.Value.Content[contentType].Schema
			} else if contentType != "application/problem+json" {
				t.Fatalf("content type = %q, want problem+json", contentType)
			}
			var value any
			if err := json.Unmarshal(res.Body.Bytes(), &value); err != nil {
				t.Fatal(err)
			}
			if err := schema.Value.VisitJSON(value); err != nil {
				t.Fatalf("OpenAPI response mismatch: %v", err)
			}
			if tc.status == 401 && value.(map[string]any)["title"] != "Unauthorized" {
				t.Fatalf("unexpected problem title: %v", value)
			}
		})
	}

	dbErr, mqttOpen = errors.New("test ping failure"), true
	res := request(handler, "/readyz", "")
	if res.Code != 503 || res.Body.String() != "{\"status\":\"not_ready\",\"checks\":{\"database\":false,\"mqtt\":true}}\n" {
		t.Fatalf("database failure produced HTTP %d: %s", res.Code, res.Body)
	}
}
