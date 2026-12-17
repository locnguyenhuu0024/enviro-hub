package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

func limitParam(params url.Values, fallback, max int) (int, error) {
	if !params.Has("limit") {
		return fallback, nil
	}
	limit, err := strconv.Atoi(params.Get("limit"))
	if err != nil || limit < 1 || limit > max {
		return 0, fmt.Errorf("Limit must be an integer between 1 and %d", max)
	}
	return limit, nil
}

func decodeCursor(value string, destination any) bool {
	data, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || base64.RawURLEncoding.EncodeToString(data) != value {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(destination) == nil && decoder.Decode(new(any)) == io.EOF
}

func encodeCursor[T deviceCursor | historyCursor | alertCursor](value T) *string {
	data, err := json.Marshal(value)
	if err != nil {
		// Values originate from the database and use JSON-compatible types.
		return nil
	}
	cursor := base64.RawURLEncoding.EncodeToString(data)
	return &cursor
}

var utcTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?Z$`)

type historyCursor struct {
	EffectiveAt *time.Time `json:"effective_at"`
	ID          int64      `json:"id"`
}

func timeParam(params url.Values, key string, fallback time.Time) (time.Time, error) {
	if !params.Has(key) {
		return fallback, nil
	}
	value := params.Get(key)
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || !utcTimestamp.MatchString(value) {
		return time.Time{}, fmt.Errorf("%s must be an RFC3339 timestamp ending in Z", key)
	}
	return parsed, nil
}

func (a api) historyQuery(raw string, now time.Time) (store.HistoryQuery, error) {
	var query store.HistoryQuery
	params, err := url.ParseQuery(raw)
	if err != nil {
		return query, errors.New("Invalid query string")
	}
	query.Metric = params.Get("metric")
	if _, ok := a.metrics[query.Metric]; !ok {
		return query, errors.New("A metric from the registry is required")
	}
	if params.Has("sensor_id") {
		sensor := params.Get("sensor_id")
		query.SensorID = &sensor
	}
	var issue *fieldError
	query.From, query.To, issue = historyRange(params, now)
	if issue != nil {
		return query, errors.New(issue.Message)
	}
	query.Limit, err = limitParam(params, 500, 5000)
	if err != nil {
		return query, err
	}
	if params.Has("cursor") {
		var cursor historyCursor
		if !decodeCursor(params.Get("cursor"), &cursor) || cursor.EffectiveAt == nil || cursor.ID <= 0 {
			return query, errors.New("Invalid cursor")
		}
		query.After = &store.HistoryPosition{EffectiveAt: *cursor.EffectiveAt, ID: cursor.ID}
	}
	return query, nil
}

func historyRange(params url.Values, now time.Time) (from, to time.Time, issue *fieldError) {
	to, err := timeParam(params, "to", now)
	if err != nil {
		return from, to, &fieldError{"to", err.Error()}
	}
	from, err = timeParam(params, "from", to.Add(-24*time.Hour))
	if err != nil {
		return from, to, &fieldError{"from", err.Error()}
	}
	if !from.Before(to) || to.Sub(from) > 31*24*time.Hour {
		return from, to, &fieldError{"from", "History range must be positive and at most 31 days"}
	}
	return from, to, nil
}

func positiveID(value string) (int64, bool) {
	id, err := strconv.ParseInt(value, 10, 64)
	return id, err == nil && id > 0
}
