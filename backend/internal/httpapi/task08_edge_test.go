package httpapi

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTask08Edge(t *testing.T) {
	web := t.TempDir()
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte("shell"), 0600); err != nil {
		t.Fatal(err)
	}
	h := New(testToken, nil, nil, nil, nil, SystemOptions{AllowedOrigins: []string{"https://app.example"}, WebDir: web})
	call := func(method, path, origin, client string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("CF-Connecting-IP", client)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/api/v1/devices", "", ""); w.Code != 401 {
		t.Errorf("unauthenticated devices = %d", w.Code)
	}
	if w := call("OPTIONS", "/api/v1/devices", "https://other.example", ""); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("disallowed ACAO")
	}
	if w := call("OPTIONS", "/api/v1/devices", "https://app.example", ""); w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != "https://app.example" {
		t.Errorf("preflight = %d", w.Code)
	}
	h = New(testToken, nil, nil, nil, nil, SystemOptions{WebDir: web})
	for i := 1; i <= 11; i++ {
		w := call("GET", "/api/v1/devices", "", fmt.Sprintf("192.0.2.%d", i))
		if i <= 10 && w.Code != 401 || i == 11 && (w.Code != 429 || w.Header().Get("Retry-After") != "900") {
			t.Errorf("attempt %d = %d, Retry-After=%q", i, w.Code, w.Header().Get("Retry-After"))
		}
	}
	for _, path := range []string{"/", "/devices/node-a"} {
		if w := call("GET", path, "", ""); w.Code != 200 || w.Header().Get("Cache-Control") != "no-cache" || w.Body.String() != "shell" {
			t.Errorf("static %s = %d", path, w.Code)
		}
	}
	for _, path := range []string{"/../index.html", "/%2e%2e/index.html", "/%5c../index.html", "/api/missing"} {
		if w := call("GET", path, "", ""); w.Code != 404 {
			t.Errorf("unsafe or reserved %s = %d", path, w.Code)
		}
	}
}
