package httpapi

import (
	"net/http"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type readingResponse struct {
	SensorID    string     `json:"sensor_id"`
	Value       any        `json:"value"`
	Unit        string     `json:"unit"`
	Quality     string     `json:"quality"`
	MeasuredAt  *time.Time `json:"measured_at"`
	ReceivedAt  time.Time  `json:"received_at"`
	TimeQuality string     `json:"time_quality"`
	BootCounter int64      `json:"boot_counter"`
	Sequence    int64      `json:"sequence"`
}

func utcTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func responseReading(row store.Reading) readingResponse {
	var value any
	switch {
	case row.ValueNum != nil:
		value = *row.ValueNum
	case row.ValueBool != nil:
		value = *row.ValueBool
	case row.ValueText != nil:
		value = *row.ValueText
	}
	return readingResponse{
		SensorID: row.SensorID, Value: value, Unit: row.Unit, Quality: row.Quality,
		MeasuredAt: utcTime(row.MeasuredAt), ReceivedAt: row.ReceivedAt.UTC(),
		TimeQuality: row.TimeQuality, BootCounter: row.BootCounter, Sequence: row.Sequence,
	}
}

type latestItem struct {
	readingResponse
	Metric string `json:"metric"`
}

func (a api) latest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := a.store.GetDevice(r.Context(), id); err != nil {
		storeProblem(w, err)
		return
	}
	rows, err := a.store.Latest(r.Context(), id)
	if err != nil {
		storeProblem(w, err)
		return
	}
	items := make([]latestItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, latestItem{responseReading(row), row.Metric})
	}
	writeJSON(w, http.StatusOK, "application/json", struct {
		NodeID string       `json:"node_id"`
		Items  []latestItem `json:"items"`
	}{id, items})
}

type historyItem struct {
	readingResponse
	EffectiveAt time.Time `json:"effective_at"`
}

func (a api) history(w http.ResponseWriter, r *http.Request) {
	query, err := a.historyQuery(r.URL.RawQuery, time.Now().UTC())
	if err != nil {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	query.NodeID = r.PathValue("id")
	if _, err := a.store.GetDevice(r.Context(), query.NodeID); err != nil {
		storeProblem(w, err)
		return
	}
	limit := query.Limit
	query.Limit++
	rows, err := a.store.History(r.Context(), query)
	if err != nil {
		storeProblem(w, err)
		return
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		next = encodeCursor(historyCursor{EffectiveAt: utcTime(&last.EffectiveAt), ID: last.ID})
	}
	items := make([]historyItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, historyItem{responseReading(row.Reading), row.EffectiveAt.UTC()})
	}
	writeJSON(w, http.StatusOK, "application/json", struct {
		NodeID     string        `json:"node_id"`
		Metric     string        `json:"metric"`
		SensorID   *string       `json:"sensor_id"`
		From       time.Time     `json:"from"`
		To         time.Time     `json:"to"`
		Items      []historyItem `json:"items"`
		NextCursor *string       `json:"next_cursor"`
	}{query.NodeID, query.Metric, query.SensorID, query.From, query.To, items, next})
}
