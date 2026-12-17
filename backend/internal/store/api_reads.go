package store

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
)

type Device struct {
	ID                              string
	Name, Hardware, FirmwareVersion *string
	Enabled                         bool
	LastSeenAt                      *time.Time
	SampleIntervalSec               int
	LastStatus                      string
	LastStatusAt                    *time.Time
	Capabilities                    []string
	CreatedAt                       time.Time
}

const deviceColumns = `node_id, name, hardware, firmware_version, enabled, last_seen_at,
 sample_interval_sec, COALESCE(last_status,''), last_status_at, capabilities, created_at`

func (s *Store) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+deviceColumns+` FROM nodes ORDER BY node_id COLLATE "C"`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Device])
}

func (s *Store) GetDevice(ctx context.Context, id string) (Device, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+deviceColumns+` FROM nodes WHERE node_id=$1`, id)
	if err != nil {
		return Device{}, err
	}
	device, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[Device])
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrUnknownNode
	}
	return device, err
}

type DeviceSensor struct {
	ID     string
	Driver string
}

func (s *Store) ListDeviceSensors(ctx context.Context, id string) ([]DeviceSensor, error) {
	rows, err := s.pool.Query(ctx, `SELECT sensor_key, driver_type FROM sensors
 WHERE node_id=$1 ORDER BY sensor_key COLLATE "C"`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DeviceSensor])
}

type Reading struct {
	SensorID, Metric, Unit, Quality, TimeQuality string
	MeasuredAt                                   *time.Time
	ReceivedAt                                   time.Time
	BootCounter, Sequence                        int64
	ValueNum                                     *float64
	ValueBool                                    *bool
	ValueText                                    *string
}

type HistoryReading struct {
	Reading
	EffectiveAt time.Time
	ID          int64
}

type HistoryPosition struct {
	EffectiveAt time.Time
	ID          int64
}

type HistoryQuery struct {
	NodeID, Metric string
	SensorID       *string
	From, To       time.Time
	After          *HistoryPosition
	Limit          int
}

const readingColumns = `sensor.sensor_key, metric.key, metric.canonical_unit, m.quality, m.time_quality,
 m.measured_at, m.received_at, m.boot_counter, m.sequence, m.value_num, m.value_bool, m.value_text`

const readingJoins = ` JOIN sensors sensor ON sensor.id=m.sensor_id
 JOIN metric_types metric ON metric.id=m.metric_type_id`

func (s *Store) Latest(ctx context.Context, id string) ([]Reading, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+readingColumns+` FROM latest_measurements m`+readingJoins+`
 WHERE sensor.node_id=$1 ORDER BY sensor.sensor_key COLLATE "C", metric.key COLLATE "C"`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Reading])
}

func (s *Store) History(ctx context.Context, query HistoryQuery) ([]HistoryReading, error) {
	var afterAt *time.Time
	var afterID int64
	if query.After != nil {
		at := query.After.EffectiveAt.Truncate(time.Microsecond)
		afterAt, afterID = &at, query.After.ID
		if !at.Equal(query.After.EffectiveAt) {
			// Every row at the preceding PostgreSQL tick is before this cursor.
			afterID = math.MaxInt64
		}
	}
	// PostgreSQL stores whole microseconds. Round both half-open bounds up
	// before pgx encodes them, preserving which stored ticks belong in the range.
	from := ceilMicrosecond(query.From)
	to := ceilMicrosecond(query.To)
	rows, err := s.pool.Query(ctx, `SELECT `+readingColumns+`, m.effective_at, m.id FROM measurements m`+readingJoins+`
 WHERE sensor.node_id=$1 AND metric.key=$2
   AND ($3::text IS NULL OR sensor.sensor_key=$3)
   AND m.effective_at >= $4 AND m.effective_at < $5
   AND ($6::timestamptz IS NULL OR (m.effective_at, m.id) > ($6, $7))
 ORDER BY m.effective_at, m.id LIMIT $8`, query.NodeID, query.Metric, query.SensorID,
		from, to, afterAt, afterID, query.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[HistoryReading])
}

func ceilMicrosecond(t time.Time) time.Time {
	return t.Add(time.Microsecond - time.Nanosecond).Truncate(time.Microsecond)
}
