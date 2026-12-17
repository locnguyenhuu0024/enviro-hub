package httpapi

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type metricType struct {
	Key         string `json:"key"`
	DisplayName string `json:"display_name"`
	Unit        string `json:"unit"`
	DataType    string `json:"data_type"`
}

func (a api) metricTypes(w http.ResponseWriter, _ *http.Request) {
	items := make([]metricType, 0, len(a.metrics))
	for key, metric := range a.metrics {
		items = append(items, metricType{key, metric.DisplayName, metric.CanonicalUnit, metric.DataType})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Key < items[j].Key })
	writeJSON(w, http.StatusOK, "application/json", struct {
		Items []metricType `json:"items"`
	}{items})
}

func (a api) systemInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, "application/json", struct {
		Version            string `json:"version"`
		TelegramConfigured bool   `json:"telegram_configured"`
		RealtimePath       string `json:"realtime_path"`
	}{a.system.Version, a.system.TelegramConfigured, "/api/v1/stream"})
}

func (a api) telegramTest(w http.ResponseWriter, r *http.Request) {
	if !a.system.TelegramConfigured {
		problem(w, http.StatusConflict, "Telegram is not configured")
		return
	}
	if err := a.store.QueueTelegramTest(r.Context()); err != nil {
		alertProblem(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

type seriesResponse struct {
	NodeID    string               `json:"node_id"`
	Metric    string               `json:"metric"`
	SensorID  string               `json:"sensor_id"`
	From      time.Time            `json:"from"`
	To        time.Time            `json:"to"`
	BucketSec int                  `json:"bucket_sec"`
	Items     []store.SeriesBucket `json:"items"`
}

func (a api) series(w http.ResponseWriter, r *http.Request) {
	q, issue := a.seriesQuery(r.URL.RawQuery, time.Now().UTC())
	if issue != nil {
		validationProblem(w, *issue)
		return
	}
	q.NodeID = r.PathValue("id")
	if _, err := a.store.GetDevice(r.Context(), q.NodeID); err != nil {
		storeProblem(w, err)
		return
	}
	items, err := a.store.Series(r.Context(), q)
	if err != nil {
		storeProblem(w, err)
		return
	}
	if items == nil {
		items = []store.SeriesBucket{}
	}
	writeJSON(w, http.StatusOK, "application/json", seriesResponse{
		q.NodeID, q.Metric, q.SensorID, q.From, q.To, q.BucketSec, items,
	})
}

func (a api) seriesQuery(raw string, now time.Time) (store.SeriesQuery, *fieldError) {
	var q store.SeriesQuery
	params, err := url.ParseQuery(raw)
	if err != nil {
		return q, &fieldError{"query", "Invalid query string"}
	}
	q.Metric = params.Get("metric")
	if a.metrics[q.Metric].DataType != "numeric" {
		return q, &fieldError{"metric", "Expected a numeric metric from the registry"}
	}
	q.SensorID = params.Get("sensor_id")
	if q.SensorID == "" {
		return q, &fieldError{"sensor_id", "A sensor key is required"}
	}
	var issue *fieldError
	q.From, q.To, issue = historyRange(params, now)
	if issue != nil {
		return q, issue
	}
	q.BucketSec, err = strconv.Atoi(params.Get("bucket_sec"))
	if err != nil || q.BucketSec < 60 || q.BucketSec > 86400 {
		return q, &fieldError{"bucket_sec", "Expected an integer from 60 to 86400"}
	}
	// Count epoch-aligned buckets intersecting the half-open range.
	size := int64(q.BucketSec)
	if bucketNumber(q.To.Add(-time.Nanosecond).Unix(), size)-bucketNumber(q.From.Unix(), size)+1 > 1000 {
		return q, &fieldError{"bucket_sec", "The range must span at most 1000 buckets"}
	}
	return q, nil
}

func bucketNumber(seconds, size int64) int64 {
	bin := seconds / size
	if seconds%size < 0 {
		bin--
	}
	return bin
}
