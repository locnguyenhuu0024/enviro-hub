package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/edge"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/realtime"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/registry"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type apiStore interface {
	ListDevices(context.Context) ([]store.Device, error)
	GetDevice(context.Context, string) (store.Device, error)
	ListDeviceSensors(context.Context, string) ([]store.DeviceSensor, error)
	Latest(context.Context, string) ([]store.Reading, error)
	History(context.Context, store.HistoryQuery) ([]store.HistoryReading, error)
	AlertRules(context.Context, string) ([]store.AlertRule, error)
	AlertRule(context.Context, int64) (store.AlertRule, error)
	CreateAlertRule(context.Context, store.AlertRuleInput) (store.AlertRule, error)
	UpdateAlertRule(context.Context, int64, int, store.AlertRuleInput) (store.AlertRule, error)
	DeleteAlertRule(context.Context, int64) error
	Alerts(context.Context, store.AlertQuery) ([]store.AlertEvent, error)
	Alert(context.Context, int64) (store.AlertEvent, error)
	AcknowledgeAlert(context.Context, int64) (store.AlertEvent, error)
	Series(context.Context, store.SeriesQuery) ([]store.SeriesBucket, error)
	QueueTelegramTest(context.Context) error
}

type SystemOptions struct {
	Version            string
	TelegramConfigured bool
	RuleEngine         ruleEngine
	AllowedOrigins     []string
	TrustedProxies     []netip.Prefix
	WebDir             string
	Limiter            *edge.Limiter
	Hub                *realtime.Hub
}

type ruleEngine interface {
	Notify(string)
	UpdateRule(context.Context, int64, int, store.AlertRuleInput) (store.AlertRule, error)
	DeleteRule(context.Context, int64) error
}

type api struct {
	store      apiStore
	metrics    registry.Metrics
	system     SystemOptions
	ruleWrites *sync.Mutex
}

func New(token string, store apiStore, metrics registry.Metrics, ping func(context.Context) error, mqttOpen func() bool, options ...SystemOptions) http.Handler {
	a := api{store: store, metrics: metrics, ruleWrites: new(sync.Mutex)}
	if len(options) > 0 {
		a.system = options[0]
	}
	if a.system.Version == "" {
		a.system.Version = "dev"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/devices", a.devices)
	mux.HandleFunc("GET /api/v1/devices/{id}", a.device)
	mux.HandleFunc("GET /api/v1/devices/{id}/latest", a.latest)
	mux.HandleFunc("GET /api/v1/devices/{id}/history", a.history)
	mux.HandleFunc("GET /api/v1/alert-rules", a.listRules)
	mux.HandleFunc("POST /api/v1/alert-rules", a.createRule)
	mux.HandleFunc("GET /api/v1/alert-rules/{rule_id}", a.getRule)
	mux.HandleFunc("PUT /api/v1/alert-rules/{rule_id}", a.updateRule)
	mux.HandleFunc("DELETE /api/v1/alert-rules/{rule_id}", a.deleteRule)
	mux.HandleFunc("GET /api/v1/alerts", a.listAlerts)
	mux.HandleFunc("GET /api/v1/alerts/{id}", a.getAlert)
	mux.HandleFunc("POST /api/v1/alerts/{id}/ack", a.ackAlert)
	mux.HandleFunc("GET /api/v1/metrics", a.metricTypes)
	mux.HandleFunc("GET /api/v1/system", a.systemInfo)
	mux.HandleFunc("GET /api/v1/devices/{id}/series", a.series)
	mux.HandleFunc("POST /api/v1/notifications/telegram/test", a.telegramTest)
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
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !edge.ServeWeb(w, r, a.system.WebDir) {
			problem(w, http.StatusNotFound, "Route not found")
		}
	})
	limiter := a.system.Limiter
	if limiter == nil {
		limiter = edge.NewLimiter()
	}
	origins := make(edge.Origins, len(a.system.AllowedOrigins))
	for _, origin := range a.system.AllowedOrigins {
		origins[origin] = struct{}{}
	}
	proxy := edge.Proxy{Trusted: a.system.TrustedProxies}
	return origins.CORS(authenticate(mux, edge.NewToken(token), proxy, limiter, a.system.Hub))
}

type readinessChecks struct {
	Database bool `json:"database"`
	MQTT     bool `json:"mqtt"`
}

func authenticate(next http.Handler, token edge.Token, proxy edge.Proxy, limiter *edge.Limiter, hub *realtime.Hub) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !edge.SafePath(r.URL.Path) {
			problem(w, http.StatusNotFound, "Route not found")
			return
		}
		if hub != nil && r.Method == http.MethodGet && r.URL.EscapedPath() == realtime.Path {
			hub.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/") || strings.HasPrefix(path.Clean(r.URL.Path), "/api/v1/") {
			valid := token.MatchesBearer(r.Header.Get("Authorization"))
			if retry := limiter.Attempt(proxy.ClientIP(r), valid, time.Now()); retry > 0 {
				edge.RateLimited(w, retry)
				return
			}
			if !valid {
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

type problemBody struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail"`
}

func problem(w http.ResponseWriter, code int, detail string) {
	writeJSON(w, code, "application/problem+json", problemBody{"about:blank", http.StatusText(code), code, detail})
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func validationProblem(w http.ResponseWriter, issues ...fieldError) {
	writeJSON(w, http.StatusBadRequest, "application/problem+json", struct {
		problemBody
		Errors []fieldError `json:"errors"`
	}{problemBody{"about:blank", "Bad Request", http.StatusBadRequest, "Invalid request"}, issues})
}

func storeProblem(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrUnknownNode) {
		problem(w, http.StatusNotFound, "Unknown device")
		return
	}
	problem(w, http.StatusInternalServerError, "Could not read device data")
}
