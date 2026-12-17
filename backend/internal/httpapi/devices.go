package httpapi

import (
	"net/http"
	"net/url"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/liveness"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type livenessResponse struct {
	State           liveness.State `json:"state"`
	LastSeenAt      *time.Time     `json:"last_seen_at"`
	StaleAfterSec   int            `json:"stale_after_sec"`
	OfflineAfterSec int            `json:"offline_after_sec"`
}

type deviceSummary struct {
	NodeID          string           `json:"node_id"`
	Name            *string          `json:"name"`
	Hardware        *string          `json:"hardware"`
	FirmwareVersion *string          `json:"firmware_version"`
	Enabled         bool             `json:"enabled"`
	Liveness        livenessResponse `json:"liveness"`
}

type deviceCursor struct {
	NodeID string `json:"node_id"`
}

func summarizeDevice(device store.Device, now time.Time) deviceSummary {
	interval := time.Duration(device.SampleIntervalSec) * time.Second
	state, stale, offline := liveness.Status(device.LastSeenAt, interval, device.LastStatus, device.LastStatusAt, now)
	return deviceSummary{
		NodeID: device.ID, Name: device.Name, Hardware: device.Hardware,
		FirmwareVersion: device.FirmwareVersion, Enabled: device.Enabled,
		Liveness: livenessResponse{state, utcTime(device.LastSeenAt), int(stale / time.Second), int(offline / time.Second)},
	}
}

func (a api) devices(w http.ResponseWriter, r *http.Request) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		problem(w, http.StatusBadRequest, "Invalid query string")
		return
	}
	status := liveness.State(params.Get("status"))
	switch status {
	case liveness.Online, liveness.Stale, liveness.Offline:
	case "":
		if params.Has("status") {
			problem(w, http.StatusBadRequest, "Invalid status")
			return
		}
	default:
		problem(w, http.StatusBadRequest, "Invalid status")
		return
	}
	limit, err := limitParam(params, 50, 200)
	if err != nil {
		problem(w, http.StatusBadRequest, err.Error())
		return
	}
	var after deviceCursor
	if params.Has("cursor") && (!decodeCursor(params.Get("cursor"), &after) || after.NodeID == "") {
		problem(w, http.StatusBadRequest, "Invalid cursor")
		return
	}
	devices, err := a.store.ListDevices(r.Context())
	if err != nil {
		storeProblem(w, err)
		return
	}
	now := time.Now()
	items := make([]deviceSummary, 0)
	var next *string
	for _, device := range devices {
		if device.ID <= after.NodeID {
			continue
		}
		item := summarizeDevice(device, now)
		if status != "" && item.Liveness.State != status {
			continue
		}
		if len(items) == limit {
			next = encodeCursor(deviceCursor{NodeID: items[limit-1].NodeID})
			break
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, "application/json", struct {
		Items      []deviceSummary `json:"items"`
		NextCursor *string         `json:"next_cursor"`
	}{items, next})
}

type sensorResponse struct {
	SensorID string `json:"sensor_id"`
	Driver   string `json:"driver"`
}

func (a api) device(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	device, err := a.store.GetDevice(r.Context(), id)
	if err != nil {
		storeProblem(w, err)
		return
	}
	sensors, err := a.store.ListDeviceSensors(r.Context(), id)
	if err != nil {
		storeProblem(w, err)
		return
	}
	items := make([]sensorResponse, 0, len(sensors))
	for _, sensor := range sensors {
		items = append(items, sensorResponse{sensor.ID, sensor.Driver})
	}
	capabilities := device.Capabilities
	if capabilities == nil {
		capabilities = []string{}
	}
	writeJSON(w, http.StatusOK, "application/json", struct {
		deviceSummary
		Capabilities      []string         `json:"capabilities"`
		SampleIntervalSec int              `json:"sample_interval_sec"`
		CreatedAt         time.Time        `json:"created_at"`
		Sensors           []sensorResponse `json:"sensors"`
	}{summarizeDevice(device, time.Now()), capabilities, device.SampleIntervalSec, device.CreatedAt.UTC(), items})
}
