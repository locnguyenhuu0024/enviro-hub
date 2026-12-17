package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
)

const validRuleBody = `{"name":"Humidity","node_id":"node-a","sensor_id":null,"metric":"humidity","operator":"gt","threshold":30,"duration_sec":3600,"recovery":{"operator":"lt","threshold":28,"duration_sec":600}}`

func task06Request(handler http.Handler, method, target, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func assertValidationField(t *testing.T, res *httptest.ResponseRecorder, field string) {
	t.Helper()
	if res.Code != http.StatusBadRequest || res.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("HTTP %d, want 400 problem+json", res.Code)
	}
	var problem struct {
		Errors []struct {
			Field   string
			Message string
		}
	}
	if err := json.Unmarshal(res.Body.Bytes(), &problem); err != nil {
		t.Fatal("decode validation problem failed")
	}
	for _, item := range problem.Errors {
		if item.Field == field && item.Message != "" {
			return
		}
	}
	t.Errorf("expected validation error for %s", field)
}

func TestTask06REDValidation(t *testing.T) {
	handler := task06ContractHandler(t)
	for _, tc := range []struct{ name, method, path, body, field string }{
		{"Hysteresis", "POST", "/api/v1/alert-rules", strings.Replace(validRuleBody, `"threshold":28`, `"threshold":31`, 1), "recovery.threshold"},
		{"UnknownField", "POST", "/api/v1/alert-rules", `{"extra":true,` + validRuleBody[1:], "extra"},
		{"WrongCaseField", "POST", "/api/v1/alert-rules", strings.Replace(validRuleBody, `"node_id"`, `"NODE_ID"`, 1), "NODE_ID"},
		{"UnknownRecoveryField", "POST", "/api/v1/alert-rules", strings.Replace(validRuleBody, `"recovery":{`, `"recovery":{"extra":1,`, 1), "recovery.extra"},
		{"BucketLimit", "GET", "/api/v1/devices/node-a/series?metric=humidity&sensor_id=sensor-a&from=2026-12-01T00:00:00Z&to=2026-12-08T00:00:00Z&bucket_sec=60", "", "bucket_sec"},
		{"MissingSensor", "GET", "/api/v1/devices/node-a/series?metric=humidity&bucket_sec=300", "", "sensor_id"},
		{"NonNumericMetric", "GET", "/api/v1/devices/node-a/series?metric=motion&sensor_id=sensor-a&bucket_sec=300", "", "metric"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertValidationField(t, task06Request(handler, tc.method, tc.path, "application/json", tc.body), tc.field)
		})
	}
}

func task06ContractHandler(t *testing.T) http.Handler {
	t.Helper()
	metrics, err := registry.LoadMetrics()
	if err != nil {
		t.Fatal("load metrics failed")
	}
	return New(testToken, contractStore{}, metrics, func(context.Context) error { return nil }, func() bool { return true })
}
