package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
)

var (
	ErrDuplicate    = errors.New("duplicate message")
	ErrUnknownNode  = errors.New("unknown node")
	ErrNodeDisabled = errors.New("node disabled")
)

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

type Telemetry struct {
	NodeID, BootID, TimeQuality string
	BootCounter, Sequence       int64
	MeasuredAt                  *time.Time
	ReceivedAt                  time.Time
	Measurements                []Measurement
}

type Measurement struct {
	SensorKey, DriverType, MetricKey, Quality string
	Value                                     any // float64, bool, string, or nil
}

type SeriesKey struct {
	SensorID  int64
	SensorKey string
	Metric    string
}

type IngestResult struct {
	Regression     bool
	LatestAdvanced []SeriesKey
}

func (s *Store) Ingest(ctx context.Context, msg Telemetry) (IngestResult, error) {
	var result IngestResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize epoch resets, disables and telemetry for this node.
		var enabled bool
		var maxBoot *int64
		err := tx.QueryRow(ctx, `SELECT enabled, max_boot_counter FROM nodes WHERE node_id=$1 FOR NO KEY UPDATE`, msg.NodeID).
			Scan(&enabled, &maxBoot)
		if err := nodeAccess(enabled, err); err != nil {
			return err
		}

		key, err := tx.Exec(ctx, `INSERT INTO telemetry_ingest_keys
   (node_id, boot_id, boot_counter, sequence, received_at) VALUES ($1,$2,$3,$4,$5)
   ON CONFLICT DO NOTHING`, msg.NodeID, msg.BootID, msg.BootCounter, msg.Sequence, msg.ReceivedAt)
		if err != nil {
			return err
		}
		if key.RowsAffected() == 0 {
			return ErrDuplicate
		}

		// Keys expire, so use retained history to recognize replays after pruning.
		var seen bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM measurements m JOIN sensors s ON s.id=m.sensor_id
			WHERE m.boot_id=$1 AND m.boot_counter=$2 AND m.sequence=$3 AND s.node_id=$4)`,
			msg.BootID, msg.BootCounter, msg.Sequence, msg.NodeID).Scan(&seen); err != nil {
			return err
		}
		if seen {
			return ErrDuplicate
		}

		result.Regression = maxBoot != nil && msg.BootCounter < *maxBoot
		sensors := make(map[string]int64)
		for _, measurement := range msg.Measurements {
			sensorID, ok := sensors[measurement.SensorKey]
			if !ok {
				sensorID, err = telemetrySensor(ctx, tx, msg.NodeID, measurement)
				if err != nil {
					return err
				}
				sensors[measurement.SensorKey] = sensorID
			}
			advanced, err := writeMeasurement(ctx, tx, msg, sensorID, measurement, !result.Regression)
			if err != nil {
				return err
			}
			if advanced {
				result.LatestAdvanced = append(result.LatestAdvanced, SeriesKey{sensorID, measurement.SensorKey, measurement.MetricKey})
			}
		}
		_, err = tx.Exec(ctx, `UPDATE nodes
   SET last_seen_at=GREATEST(last_seen_at,$2), max_boot_counter=GREATEST(max_boot_counter,$3)
   WHERE node_id=$1`, msg.NodeID, msg.ReceivedAt, msg.BootCounter)
		return err
	})
	if err != nil {
		result.LatestAdvanced = nil
	}
	return result, err
}

func telemetrySensor(ctx context.Context, tx pgx.Tx, nodeID string, m Measurement) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO sensors (node_id,sensor_key,driver_type) VALUES ($1,$2,$3)
  ON CONFLICT (node_id,sensor_key) DO UPDATE
  SET driver_type = CASE WHEN EXCLUDED.sensor_key = $4 THEN EXCLUDED.driver_type ELSE sensors.driver_type END
  RETURNING id`, nodeID, m.SensorKey, m.DriverType, protocol.NodeSensor).Scan(&id)
	return id, err
}

func writeMeasurement(ctx context.Context, tx pgx.Tx, msg Telemetry, sensorID int64, m Measurement, updateLatest bool) (bool, error) {
	var number *float64
	var boolean *bool
	var str *string
	switch value := m.Value.(type) {
	case float64:
		number = &value
	case bool:
		boolean = &value
	case string:
		str = &value
	case nil:
	default:
		return false, errors.New("invalid measurement value")
	}
	args := []any{sensorID, m.MetricKey, msg.BootID, msg.BootCounter, msg.Sequence, msg.MeasuredAt, msg.ReceivedAt,
		msg.TimeQuality, number, boolean, str, m.Quality}
	// A missing metric type makes the scalar subquery NULL, forcing a rollback.
	const values = `(sensor_id,metric_type_id,boot_id,boot_counter,sequence,measured_at,received_at,
  time_quality,value_num,value_bool,value_text,quality)
  VALUES ($1,(SELECT id FROM metric_types WHERE key=$2),$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`
	if _, err := tx.Exec(ctx, "INSERT INTO measurements "+values, args...); err != nil {
		return false, err
	}
	if !updateLatest {
		return false, nil
	}
	tag, err := tx.Exec(ctx, "INSERT INTO latest_measurements "+values+`
  ON CONFLICT (sensor_id,metric_type_id) DO UPDATE SET
   boot_id=EXCLUDED.boot_id, boot_counter=EXCLUDED.boot_counter, sequence=EXCLUDED.sequence,
   measured_at=EXCLUDED.measured_at, received_at=EXCLUDED.received_at, time_quality=EXCLUDED.time_quality,
   value_num=EXCLUDED.value_num, value_bool=EXCLUDED.value_bool, value_text=EXCLUDED.value_text, quality=EXCLUDED.quality
  WHERE (EXCLUDED.boot_counter, EXCLUDED.sequence) > (latest_measurements.boot_counter, latest_measurements.sequence)`, args...)
	return tag.RowsAffected() != 0, err
}

func (s *Store) PruneIngestKeys(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM telemetry_ingest_keys WHERE received_at < now() - interval '7 days'`)
	return err
}
