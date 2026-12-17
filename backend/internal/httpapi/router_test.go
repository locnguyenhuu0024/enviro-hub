package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
)

const testToken = "test-bearer"

func request(handler http.Handler, target, auth string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	return res
}

func TestBearerRequired(t *testing.T) {
	handler := New(testToken, nil, nil, nil, nil)
	for _, auth := range []string{"", "Bearer test-bearex"} {
		res := request(handler, "/api/v1/devices", auth)
		if res.Code != 401 || res.Header().Get("WWW-Authenticate") != "Bearer" || res.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("authorization %q produced HTTP %d and headers %v, want 401 bearer problem", auth, res.Code, res.Header())
		}
	}
}

func TestInvalidHistoryParameters(t *testing.T) {
	handler := New(testToken, nil, registry.Metrics{"temperature": {}}, nil, nil)
	for _, query := range []string{
		"metric=temperature&from=2026-12-17T00:00:00%2B00:00",
		"metric=temperature&from=2026-01-01T00:00:00Z&to=2026-02-02T00:00:00Z",
		"metric=temperature&limit=0",
		"metric=temperature&limit=5001",
		"metric=temperature&cursor=%21not-base64",
		"metric=temperature&from=2026-12-17T00:00:00Z&to=2026-12-17T00:00:00Z",
		"metric=unknown",
		"",
	} {
		res := request(handler, "/api/v1/devices/node-a/history?"+query, "Bearer "+testToken)
		if res.Code != 400 || res.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("query %q produced HTTP %d, want 400 problem", query, res.Code)
		}
	}
}
