package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

const maxRuleBody = 16 * 1024

var sensorKey = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

type conditionBody struct {
	Operator    string   `json:"operator"`
	Threshold   *float64 `json:"threshold"`
	DurationSec *int     `json:"duration_sec"`
}

type ruleBody struct {
	Name     string  `json:"name"`
	Enabled  *bool   `json:"enabled"`
	NodeID   string  `json:"node_id"`
	SensorID *string `json:"sensor_id"`
	Metric   string  `json:"metric"`
	conditionBody
	Recovery       conditionBody `json:"recovery"`
	CooldownSec    *int          `json:"cooldown_sec"`
	NotifyTelegram *bool         `json:"notify_telegram"`
}

type ruleUpdateBody struct {
	ruleBody
	Version *int `json:"version"`
}

func readRuleJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		problem(w, http.StatusUnsupportedMediaType, "Expected application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRuleBody)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var oversized *http.MaxBytesError
		if errors.As(err, &oversized) {
			problem(w, http.StatusRequestEntityTooLarge, "Request body exceeds 16 KiB")
		} else {
			validationProblem(w, fieldError{"body", "Could not read request body"})
		}
		return false
	}
	var fields map[string]json.RawMessage
	if !utf8.Valid(data) || json.Unmarshal(data, &fields) != nil || fields == nil {
		validationProblem(w, fieldError{"body", "Expected a JSON object"})
		return false
	}
	_, updating := dest.(*ruleUpdateBody)
	if issue := checkRuleFields(fields, updating); issue != nil {
		validationProblem(w, *issue)
		return false
	}
	if err := json.Unmarshal(data, dest); err != nil {
		field := "body"
		var typeError *json.UnmarshalTypeError
		if errors.As(err, &typeError) && typeError.Field != "" {
			field = typeError.Field
		}
		validationProblem(w, fieldError{field, "Invalid field value"})
		return false
	}
	return true
}

func checkRuleFields(fields map[string]json.RawMessage, updating bool) *fieldError {
	for name, value := range fields {
		switch name {
		case "name", "node_id", "metric", "operator", "threshold", "duration_sec", "sensor_id":
		case "enabled", "notify_telegram", "cooldown_sec":
			if bytes.Equal(value, []byte("null")) {
				return &fieldError{name, "Null is not allowed"}
			}
		case "recovery":
			var recovery map[string]json.RawMessage
			if err := json.Unmarshal(value, &recovery); err != nil || recovery == nil {
				return &fieldError{"recovery", "Expected a recovery condition object"}
			}
			for key := range recovery {
				switch key {
				case "operator", "threshold", "duration_sec":
				default:
					return &fieldError{"recovery." + key, "Unknown field"}
				}
			}
		case "version":
			if !updating {
				return &fieldError{name, "Unknown field"}
			}
		default:
			return &fieldError{name, "Unknown field"}
		}
	}
	return nil
}

func checkCondition(body conditionBody, prefix string, issues []fieldError) []fieldError {
	if body.Operator != "gt" && body.Operator != "lt" {
		issues = append(issues, fieldError{prefix + "operator", "Expected gt or lt"})
	}
	if body.Threshold == nil {
		issues = append(issues, fieldError{prefix + "threshold", "A finite threshold is required"})
	}
	if body.DurationSec == nil || *body.DurationSec < 0 || *body.DurationSec > 604800 {
		issues = append(issues, fieldError{prefix + "duration_sec", "Expected an integer from 0 to 604800"})
	}
	return issues
}

func (a api) validateRule(w http.ResponseWriter, r *http.Request, body ruleBody) (store.AlertRuleInput, bool) {
	var issues []fieldError
	if length := utf8.RuneCountInString(body.Name); length < 1 || length > 100 || strings.ContainsRune(body.Name, 0) {
		issues = append(issues, fieldError{"name", "Expected a name of 1 to 100 characters"})
	}
	if !protocol.ValidNodeID(body.NodeID) {
		issues = append(issues, fieldError{"node_id", "Invalid node ID"})
	}
	if body.SensorID != nil && !sensorKey.MatchString(*body.SensorID) {
		issues = append(issues, fieldError{"sensor_id", "Expected a sensor key or null"})
	}
	if a.metrics[body.Metric].DataType != "numeric" {
		issues = append(issues, fieldError{"metric", "Expected a numeric metric from the registry"})
	}
	issues = checkCondition(body.conditionBody, "", issues)
	issues = checkCondition(body.Recovery, "recovery.", issues)
	if (body.Operator == "gt" || body.Operator == "lt") && body.Operator == body.Recovery.Operator {
		issues = append(issues, fieldError{"recovery.operator", "Recovery operator must be the opposite of operator"})
	}
	if body.Threshold != nil && body.Recovery.Threshold != nil {
		if (body.Operator == "gt" && *body.Recovery.Threshold > *body.Threshold) ||
			(body.Operator == "lt" && *body.Recovery.Threshold < *body.Threshold) {
			issues = append(issues, fieldError{"recovery.threshold", "Recovery threshold must be on the recovery side of the trigger threshold"})
		}
	}
	if body.CooldownSec != nil && (*body.CooldownSec < 0 || *body.CooldownSec > 86400) {
		issues = append(issues, fieldError{"cooldown_sec", "Expected an integer from 0 to 86400"})
	}
	if len(issues) != 0 {
		validationProblem(w, issues...)
		return store.AlertRuleInput{}, false
	}
	if _, err := a.store.GetDevice(r.Context(), body.NodeID); err != nil {
		if errors.Is(err, store.ErrUnknownNode) {
			validationProblem(w, fieldError{"node_id", "Node is not provisioned"})
		} else {
			alertProblem(w, err)
		}
		return store.AlertRuleInput{}, false
	}
	input := store.AlertRuleInput{
		Name: body.Name, Enabled: body.Enabled == nil || *body.Enabled,
		NodeID: body.NodeID, SensorID: body.SensorID, Metric: body.Metric,
		AlertCondition: store.AlertCondition{
			Operator: body.Operator, Threshold: *body.Threshold, DurationSec: *body.DurationSec,
		},
		Recovery: store.AlertCondition{
			Operator: body.Recovery.Operator, Threshold: *body.Recovery.Threshold, DurationSec: *body.Recovery.DurationSec,
		},
		CooldownSec: 600, NotifyTelegram: body.NotifyTelegram == nil || *body.NotifyTelegram,
	}
	if body.CooldownSec != nil {
		input.CooldownSec = *body.CooldownSec
	}
	return input, true
}

func alertProblem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		problem(w, http.StatusNotFound, "Unknown alert or rule")
	case errors.Is(err, store.ErrRuleConflict):
		problem(w, http.StatusConflict, "Alert rule version conflict")
	case errors.Is(err, store.ErrRuleLimit):
		problem(w, http.StatusConflict, "Alert rule limit reached")
	default:
		problem(w, http.StatusInternalServerError, "Could not access alert data")
	}
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, ok := positiveID(r.PathValue(name))
	if !ok {
		validationProblem(w, fieldError{name, "Expected a positive integer"})
	}
	return id, ok
}

func (a api) listRules(w http.ResponseWriter, r *http.Request) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		validationProblem(w, fieldError{"query", "Invalid query string"})
		return
	}
	nodeID := params.Get("node_id")
	if params.Has("node_id") && !protocol.ValidNodeID(nodeID) {
		validationProblem(w, fieldError{"node_id", "Invalid node ID"})
		return
	}
	items, err := a.store.AlertRules(r.Context(), nodeID)
	if err != nil {
		alertProblem(w, err)
		return
	}
	if items == nil {
		items = []store.AlertRule{}
	}
	writeJSON(w, http.StatusOK, "application/json", struct {
		Items []store.AlertRule `json:"items"`
	}{items})
}

func (a api) getRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "rule_id")
	if !ok {
		return
	}
	rule, err := a.store.AlertRule(r.Context(), id)
	if err != nil {
		alertProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, "application/json", rule)
}

func (a api) createRule(w http.ResponseWriter, r *http.Request) {
	var body ruleBody
	if !readRuleJSON(w, r, &body) {
		return
	}
	input, ok := a.validateRule(w, r, body)
	if !ok {
		return
	}
	a.ruleWrites.Lock()
	rule, err := a.store.CreateAlertRule(r.Context(), input)
	if err == nil {
		a.broadcastRule("created", rule.ID, rule.Version)
	}
	a.ruleWrites.Unlock()
	if err != nil {
		alertProblem(w, err)
		return
	}
	if a.system.RuleEngine != nil {
		a.system.RuleEngine.Notify(rule.NodeID)
	}
	w.Header().Set("Location", "/api/v1/alert-rules/"+strconv.FormatInt(rule.ID, 10))
	writeJSON(w, http.StatusCreated, "application/json", rule)
}

func (a api) updateRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "rule_id")
	if !ok {
		return
	}
	var body ruleUpdateBody
	if !readRuleJSON(w, r, &body) {
		return
	}
	if body.Version == nil || *body.Version <= 0 {
		validationProblem(w, fieldError{"version", "A positive integer version is required"})
		return
	}
	input, ok := a.validateRule(w, r, body.ruleBody)
	if !ok {
		return
	}
	update := a.store.UpdateAlertRule
	if a.system.RuleEngine != nil {
		update = a.system.RuleEngine.UpdateRule
	}
	a.ruleWrites.Lock()
	rule, err := update(r.Context(), id, *body.Version, input)
	if err == nil {
		a.broadcastRule("updated", rule.ID, rule.Version)
	}
	a.ruleWrites.Unlock()
	if err != nil {
		alertProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, "application/json", rule)
}

func (a api) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "rule_id")
	if !ok {
		return
	}
	remove := a.store.DeleteAlertRule
	if a.system.RuleEngine != nil {
		remove = a.system.RuleEngine.DeleteRule
	}
	// REST rule writes are serialized so a delete publishes the last version.
	a.ruleWrites.Lock()
	var version int
	if a.system.Hub != nil {
		rule, err := a.store.AlertRule(r.Context(), id)
		if err != nil {
			a.ruleWrites.Unlock()
			alertProblem(w, err)
			return
		}
		version = rule.Version
	}
	err := remove(r.Context(), id)
	if err == nil {
		a.broadcastRule("deleted", id, version)
	}
	a.ruleWrites.Unlock()
	if err != nil {
		alertProblem(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
