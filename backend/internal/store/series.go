package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type SeriesQuery struct {
	NodeID, Metric, SensorID string
	From, To                 time.Time
	BucketSec                int
}

type SeriesBucket struct {
	BucketStart time.Time `json:"bucket_start"`
	Count       int64     `json:"count"`
	Min         *float64  `json:"min"`
	Max         *float64  `json:"max"`
	Avg         *float64  `json:"avg"`
	ErrorCount  int64     `json:"error_count"`
}

func (s *Store) Series(ctx context.Context, q SeriesQuery) ([]SeriesBucket, error) {
	rows, err := s.pool.Query(ctx, `SELECT date_bin($6 * interval '1 second', m.effective_at, TIMESTAMPTZ 'epoch') AS bucket,
 count(m.value_num) FILTER (WHERE m.quality <> 'sensor_error'),
 min(m.value_num) FILTER (WHERE m.quality <> 'sensor_error'),
 max(m.value_num) FILTER (WHERE m.quality <> 'sensor_error'),
 avg(m.value_num) FILTER (WHERE m.quality <> 'sensor_error'),
 count(*) FILTER (WHERE m.quality = 'sensor_error')
 FROM measurements m`+readingJoins+`
 WHERE sensor.node_id=$1 AND metric.key=$2 AND sensor.sensor_key=$3 AND m.effective_at >= $4 AND m.effective_at < $5
 GROUP BY bucket ORDER BY bucket`, q.NodeID, q.Metric, q.SensorID,
		ceilMicrosecond(q.From), ceilMicrosecond(q.To), q.BucketSec)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeriesBucket, error) {
		bucket, err := pgx.RowToStructByPos[SeriesBucket](row)
		bucket.BucketStart = bucket.BucketStart.UTC()
		return bucket, err
	})
}
