package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type readStore interface {
	ListDevices(context.Context) ([]store.Device, error)
	GetDevice(context.Context, string) (store.Device, error)
	ListDeviceSensors(context.Context, string) ([]store.DeviceSensor, error)
	Latest(context.Context, string) ([]store.Reading, error)
	History(context.Context, store.HistoryQuery) ([]store.HistoryReading, error)
}

type api struct {
	store   readStore
	metrics registry.Metrics
}

func New(token string, store readStore, metrics registry.Metrics, ping func(context.Context) error, mqttOpen func() bool) http.Handler {
	a := api{store: store, metrics: metrics}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/devices", a.devices)
	mux.HandleFunc("GET /api/v1/devices/{id}", a.device)
	mux.HandleFunc("GET /api/v1/devices/{id}/latest", a.latest)
	mux.HandleFunc("GET /api/v1/devices/{id}/history", a.history)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, "application/json", struct {
			Status string `json:"status"`
		}{"ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		checks := readinessChecks{Database: ping(r.Context()) == nil, MQTT: mqttOpen()}
		status, code := "ready", http.StatusOK
		if !checks.Database || !checks.MQTT {
			status, code = "not_ready", http.StatusServiceUnavailable
		}
		writeJSON(w, code, "application/json", struct {
			Status string          `json:"status"`
			Checks readinessChecks `json:"checks"`
		}{status, checks})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		problem(w, http.StatusNotFound, "Route not found")
	})
	return authenticate(mux, token)
}

type readinessChecks struct {
	Database bool `json:"database"`
	MQTT     bool `json:"mqtt"`
}

func authenticate(next http.Handler, token string) http.Handler {
	expected := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			scheme, supplied, separated := strings.Cut(r.Header.Get("Authorization"), " ")
			actual := sha256.Sum256([]byte(supplied))
			if token == "" || !separated || !strings.EqualFold(scheme, "Bearer") ||
				subtle.ConstantTimeCompare(actual[:], expected[:]) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				problem(w, http.StatusUnauthorized, "A valid bearer token is required")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, contentType string, value any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, code int, detail string) {
	writeJSON(w, code, "application/problem+json", struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}{"about:blank", http.StatusText(code), code, detail})
}

func storeProblem(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrUnknownNode) {
		problem(w, http.StatusNotFound, "Unknown device")
		return
	}
	problem(w, http.StatusInternalServerError, "Could not read device data")
}
