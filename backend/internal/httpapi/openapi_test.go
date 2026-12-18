package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type contractStore struct{}

func (contractStore) AlertRules(context.Context, string) ([]store.AlertRule, error) {
	return []store.AlertRule{contractRule(store.AlertRuleInput{
		Name: "Humidity", Enabled: true, NodeID: "node-a", Metric: "humidity",
		AlertCondition: store.AlertCondition{Operator: "gt", Threshold: 30, DurationSec: 3600},
		Recovery:       store.AlertCondition{Operator: "lt", Threshold: 28, DurationSec: 600},
		CooldownSec:    600, NotifyTelegram: true,
	})}, nil
}

func (c contractStore) AlertRule(ctx context.Context, id int64) (store.AlertRule, error) {
	if id != 1 {
		return store.AlertRule{}, store.ErrNotFound
	}
	rules, err := c.AlertRules(ctx, "")
	return rules[0], err
}

func (contractStore) CreateAlertRule(_ context.Context, input store.AlertRuleInput) (store.AlertRule, error) {
	return contractRule(input), nil
}

func (contractStore) UpdateAlertRule(_ context.Context, id int64, version int, input store.AlertRuleInput) (store.AlertRule, error) {
	if id != 1 {
		return store.AlertRule{}, store.ErrNotFound
	}
	if version != 1 {
		return store.AlertRule{}, store.ErrRuleConflict
	}
	rule := contractRule(input)
	rule.Version++
	return rule, nil
}

func (contractStore) DeleteAlertRule(_ context.Context, id int64) error {
	if id != 1 {
		return store.ErrNotFound
	}
	return nil
}

func (c contractStore) Alerts(ctx context.Context, _ store.AlertQuery) ([]store.AlertEvent, error) {
	event, err := c.Alert(ctx, 1)
	return []store.AlertEvent{event}, err
}

func (contractStore) Alert(_ context.Context, id int64) (store.AlertEvent, error) {
	if id != 1 {
		return store.AlertEvent{}, store.ErrNotFound
	}
	now := time.Now().UTC()
	return store.AlertEvent{
		ID: 1, RuleID: &id, RuleSnapshot: json.RawMessage(`{"name":"Humidity"}`),
		NodeID: "node-a", SensorID: "temp", Metric: "humidity", Unit: "%RH", State: "firing",
		TriggeredAt: now, TriggerValue: 31, TriggerEffectiveAt: now, Revision: 1,
	}, nil
}

func (c contractStore) AlertDetail(ctx context.Context, id int64) (store.AlertEventDetail, error) {
	event, err := c.Alert(ctx, id)
	return store.AlertEventDetail{AlertEvent: event, Deliveries: []store.NotificationDelivery{}}, err
}

func (c contractStore) AcknowledgeAlert(ctx context.Context, id int64) (store.AlertEvent, error) {
	event, err := c.Alert(ctx, id)
	if err != nil {
		return store.AlertEvent{}, err
	}
	now := time.Now().UTC()
	event.AcknowledgedAt, event.Revision = &now, event.Revision+1
	return event, nil
}

func (contractStore) Series(context.Context, store.SeriesQuery) ([]store.SeriesBucket, error) {
	at := time.Now().UTC().Truncate(5 * time.Minute)
	value := 30.0
	return []store.SeriesBucket{
		{BucketStart: at.Add(-5 * time.Minute), Count: 1, Min: &value, Max: &value, Avg: &value, ErrorCount: 1},
		{BucketStart: at, ErrorCount: 2},
	}, nil
}

func (contractStore) QueueTelegramTest(context.Context) error { return nil }

func contractRule(input store.AlertRuleInput) store.AlertRule {
	now := time.Now().UTC()
	return store.AlertRule{AlertRuleInput: input, ID: 1, Version: 1, CreatedAt: now, UpdatedAt: now, States: []store.AlertState{}}
}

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
	spec := loadOpenAPI(t)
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
	t.Run("Task06", func(t *testing.T) { testTask06OpenAPI(t, spec) })
	t.Run("AlertDetail", func(t *testing.T) {
		const path = "/api/v1/alerts/{id}"
		res := request(handler, "/api/v1/alerts/1", auth)
		assertOpenAPIResponse(t, spec, "GET", path, 200, res)
		var detail map[string]json.RawMessage
		if err := json.Unmarshal(res.Body.Bytes(), &detail); err != nil {
			t.Fatal(err)
		}
		if got := string(detail["deliveries"]); got != "[]" {
			t.Errorf("deliveries = %q, want []", got)
		}
		schema := spec.Paths.Find(path).Get.Responses.Status(200).Value.Content["application/json"].Schema
		if schema.Ref != "#/components/schemas/AlertEventDetail" {
			t.Errorf("detail response schema = %q, want AlertEventDetail", schema.Ref)
		}
	})

}

func loadOpenAPI(t *testing.T) *openapi3.T {
	t.Helper()
	spec, err := openapi3.NewLoader().LoadFromFile(filepath.Join("..", "..", "..", "protocol", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func testTask06OpenAPI(t *testing.T, spec *openapi3.T) {
	metrics, err := registry.LoadMetrics()
	if err != nil {
		t.Fatal("load metrics failed")
	}
	handler := New(testToken, contractStore{}, metrics, nil, nil, SystemOptions{Version: "test-version", TelegramConfigured: true})
	disabled := New(testToken, contractStore{}, metrics, nil, nil)
	const rules = "/api/v1/alert-rules"
	const rule = rules + "/{rule_id}"
	const alerts = "/api/v1/alerts"
	const alert = alerts + "/{id}"
	const series = "/api/v1/devices/{id}/series"
	const seriesTarget = "/api/v1/devices/node-a/series?metric=humidity&sensor_id=temp&bucket_sec=300"
	const telegram = "/api/v1/notifications/telegram/test"
	const mimeJSON = "application/json"
	for _, tc := range []struct {
		method, path, target, contentType, body string
		status                                  int
		noAuth                                  bool
	}{
		{"GET", rules, rules, "", "", 200, false},
		{"GET", rules, rules + "?node_id=!", "", "", 400, false},
		{"POST", rules, rules, mimeJSON, validRuleBody, 201, false},
		{"POST", rules, rules, mimeJSON, strings.Replace(validRuleBody, "node-a", "node-b", 1), 400, false},
		{"POST", rules, rules, "text/plain", validRuleBody, 415, false},
		{"POST", rules, rules, mimeJSON, strings.Repeat(" ", maxRuleBody+1), 413, false},
		{"GET", rule, rules + "/1", "", "", 200, false},
		{"GET", rule, rules + "/0", "", "", 400, false},
		{"GET", rule, rules + "/2", "", "", 404, false},
		{"PUT", rule, rules + "/1", mimeJSON, `{"version":1,` + validRuleBody[1:], 200, false},
		{"PUT", rule, rules + "/1", mimeJSON, validRuleBody, 400, false},
		{"PUT", rule, rules + "/1", mimeJSON, `{"version":2,` + validRuleBody[1:], 409, false},
		{"DELETE", rule, rules + "/1", "", "", 204, false},
		{"DELETE", rule, rules + "/2", "", "", 404, false},
		{"GET", alerts, alerts, "", "", 200, false},
		{"GET", alerts, alerts + "?from=bad", "", "", 400, false},
		{"GET", alert, alerts + "/1", "", "", 200, false},
		{"GET", alert, alerts + "/2", "", "", 404, false},
		{"POST", alert + "/ack", alerts + "/1/ack", "", "", 200, false},
		{"POST", alert + "/ack", alerts + "/2/ack", "", "", 404, false},
		{"GET", "/api/v1/metrics", "/api/v1/metrics", "", "", 200, false},
		{"GET", "/api/v1/metrics", "/api/v1/metrics", "", "", 401, true},
		{"GET", "/api/v1/system", "/api/v1/system", "", "", 200, false},
		{"GET", "/api/v1/system", "/api/v1/system", "", "", 401, true},
		{"GET", series, seriesTarget, "", "", 200, false},
		{"GET", series, seriesTarget + "&from=bad", "", "", 400, false},
		{"POST", telegram, telegram, "", "", 202, false},
		{"POST", telegram, telegram, "", "", 409, false},
	} {
		t.Run(tc.method+" "+tc.target+"/"+strconv.Itoa(tc.status), func(t *testing.T) {
			selected := handler
			if tc.path == telegram && tc.status == 409 {
				selected = disabled
			}
			var res *httptest.ResponseRecorder
			if tc.noAuth {
				res = request(selected, tc.target, "")
			} else {
				res = task06Request(selected, tc.method, tc.target, tc.contentType, tc.body)
			}
			assertOpenAPIResponse(t, spec, tc.method, tc.path, tc.status, res)
			if tc.status == 201 && res.Header().Get("Location") != rules+"/1" {
				t.Error("created rule Location is incorrect")
			}
		})
	}
}

func assertOpenAPIResponse(t *testing.T, spec *openapi3.T, method, path string, status int, res *httptest.ResponseRecorder) {
	t.Helper()
	if res.Code != status {
		t.Fatalf("HTTP %d, want %d for %s %s", res.Code, status, method, path)
	}
	item := spec.Paths.Find(path)
	if item == nil || item.GetOperation(method) == nil {
		t.Fatalf("OpenAPI operation is missing for %s %s", method, path)
	}
	response := item.GetOperation(method).Responses.Status(status)
	if response == nil || response.Value == nil {
		t.Fatalf("HTTP %d is undocumented", status)
	}
	contentType := res.Header().Get("Content-Type")
	if len(response.Value.Content) == 0 {
		if contentType != "" || res.Body.Len() != 0 {
			t.Fatal("unexpected body for an empty response")
		}
		return
	}
	content := response.Value.Content[contentType]
	if content == nil || content.Schema == nil {
		t.Fatalf("HTTP %d and content type %q are undocumented", status, contentType)
	}
	var value any
	if err := json.Unmarshal(res.Body.Bytes(), &value); err != nil {
		t.Fatal("response is not valid JSON")
	}
	if err := content.Schema.Value.VisitJSON(value); err != nil {
		t.Fatalf("OpenAPI response mismatch: %v", err)
	}
}
