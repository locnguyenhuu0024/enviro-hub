package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type alertDetailStore interface {
	AlertDetail(context.Context, int64) (store.AlertEventDetail, error)
}

var _ alertDetailStore = (*store.Store)(nil)

type alertCursor struct {
	TriggeredAt *time.Time `json:"triggered_at"`
	ID          int64      `json:"id"`
}

func alertQuery(raw string) (store.AlertQuery, *fieldError) {
	q := store.AlertQuery{State: "all"}
	params, err := url.ParseQuery(raw)
	if err != nil {
		return q, &fieldError{"query", "Invalid query string"}
	}
	if params.Has("state") {
		q.State = params.Get("state")
		if q.State != "all" && q.State != "resolved" && q.State != "firing" {
			return q, &fieldError{"state", "Expected all, firing or resolved"}
		}
	}
	if params.Has("node_id") {
		q.NodeID = params.Get("node_id")
		if !protocol.ValidNodeID(q.NodeID) {
			return q, &fieldError{"node_id", "Invalid node ID"}
		}
	}
	if params.Has("rule_id") {
		id, ok := positiveID(params.Get("rule_id"))
		if !ok {
			return q, &fieldError{"rule_id", "Expected a positive integer"}
		}
		q.RuleID = &id
	}
	for _, bound := range []struct {
		key string
		set **time.Time
	}{{"from", &q.From}, {"to", &q.To}} {
		if params.Has(bound.key) {
			at, err := timeParam(params, bound.key, time.Time{})
			if err != nil {
				return q, &fieldError{bound.key, err.Error()}
			}
			*bound.set = &at
		}
	}
	if q.From != nil && q.To != nil && !q.From.Before(*q.To) {
		return q, &fieldError{"from", "Expected from to precede to"}
	}
	q.Limit, err = limitParam(params, 50, 200)
	if err != nil {
		return q, &fieldError{"limit", err.Error()}
	}
	if params.Has("cursor") {
		var cursor alertCursor
		if !decodeCursor(params.Get("cursor"), &cursor) || cursor.TriggeredAt == nil || cursor.ID <= 0 {
			return q, &fieldError{"cursor", "Invalid cursor"}
		}
		q.AfterAt, q.AfterID = cursor.TriggeredAt, cursor.ID
	}
	return q, nil
}

func (a api) listAlerts(w http.ResponseWriter, r *http.Request) {
	q, issue := alertQuery(r.URL.RawQuery)
	if issue != nil {
		validationProblem(w, *issue)
		return
	}
	limit := q.Limit
	q.Limit++
	items, err := a.store.Alerts(r.Context(), q)
	if err != nil {
		alertProblem(w, err)
		return
	}
	if items == nil {
		items = []store.AlertEvent{}
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		last := items[limit-1]
		next = encodeCursor(alertCursor{TriggeredAt: utcTime(&last.TriggeredAt), ID: last.ID})
	}
	writeJSON(w, http.StatusOK, "application/json", struct {
		Items      []store.AlertEvent `json:"items"`
		NextCursor *string            `json:"next_cursor"`
	}{items, next})
}

func (a api) getAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	reader, ok := a.store.(alertDetailStore)
	if !ok {
		problem(w, http.StatusInternalServerError, "Could not access alert data")
		return
	}
	event, err := reader.AlertDetail(r.Context(), id)
	if err != nil {
		alertProblem(w, err)
		return
	}
	writeJSON(w, http.StatusOK, "application/json", event)
}

func (a api) ackAlert(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	event, err := a.store.AcknowledgeAlert(r.Context(), id)
	if err != nil {
		alertProblem(w, err)
		return
	}
	if a.system.Hub != nil && event.AcknowledgedAt != nil {
		a.system.Hub.Broadcast("alert", alertUpdate{"acked", event})
	}
	writeJSON(w, http.StatusOK, "application/json", event)
}
