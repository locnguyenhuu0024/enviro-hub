package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/protocol"
)

var ErrNodeExists = errors.New("node already exists")

type Node struct {
	ID         string
	Enabled    bool
	LastSeenAt *time.Time
}

func nodeAccess(enabled bool, err error) error {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrUnknownNode
	case err != nil:
		return err
	case !enabled:
		return ErrNodeDisabled
	default:
		return nil
	}
}

func (s *Store) CheckNode(ctx context.Context, nodeID string) error {
	var enabled bool
	err := s.pool.QueryRow(ctx, `SELECT enabled FROM nodes WHERE node_id=$1`, nodeID).Scan(&enabled)
	return nodeAccess(enabled, err)
}

func (s *Store) AddNode(ctx context.Context, id, name, hardware string, interval int) error {
	tag, err := s.pool.Exec(ctx, `INSERT INTO nodes (node_id,name,hardware,sample_interval_sec)
  VALUES ($1,NULLIF($2,''),NULLIF($3,''),$4) ON CONFLICT (node_id) DO NOTHING`, id, name, hardware, interval)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNodeExists
	}
	return err
}

func (s *Store) DisableNode(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE nodes SET enabled=false WHERE node_id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrUnknownNode
	}
	return err
}

func (s *Store) ListNodes(ctx context.Context) ([]Node, error) {
	rows, err := s.pool.Query(ctx, `SELECT node_id AS id, enabled, last_seen_at FROM nodes ORDER BY node_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Node])
}

func (s *Store) ResetEpoch(ctx context.Context, id string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE nodes SET max_boot_counter=NULL WHERE node_id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrUnknownNode
		}
		_, err = tx.Exec(ctx, `DELETE FROM latest_measurements USING sensors
   WHERE latest_measurements.sensor_id=sensors.id AND sensors.node_id=$1`, id)
		return err
	})
}

func (s *Store) ApplyNodeMessage(ctx context.Context, kind string, msg protocol.Message, receivedAt time.Time) error {
	switch kind {
	case protocol.Heartbeat:
		tag, err := s.pool.Exec(ctx, `UPDATE nodes SET last_seen_at=GREATEST(last_seen_at,$2), current_boot_id=$3
   WHERE node_id=$1 AND enabled`, msg.NodeID, receivedAt, msg.BootID)
		if err == nil && tag.RowsAffected() == 0 {
			return s.CheckNode(ctx, msg.NodeID)
		}
		return err
	case protocol.Status:
		tag, err := s.pool.Exec(ctx, `UPDATE nodes SET last_status=$2, last_status_at=$3
   WHERE node_id=$1 AND enabled`, msg.NodeID, msg.State, receivedAt)
		if err == nil && tag.RowsAffected() == 0 {
			return s.CheckNode(ctx, msg.NodeID)
		}
		return err
	case protocol.Metadata:
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE nodes SET hardware=$2, firmware_version=$3, capabilities=$4,
    sample_interval_sec=$5, current_boot_id=$6 WHERE node_id=$1 AND enabled`,
				msg.NodeID, msg.Hardware, msg.FirmwareVersion, msg.Capabilities, protocol.Integer(msg.Interval), msg.BootID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var enabled bool
				err := tx.QueryRow(ctx, `SELECT enabled FROM nodes WHERE node_id=$1`, msg.NodeID).Scan(&enabled)
				return nodeAccess(enabled, err)
			}
			for _, sensor := range msg.Sensors {
				if _, err := tx.Exec(ctx, `INSERT INTO sensors (node_id,sensor_key,driver_type) VALUES ($1,$2,$3)
     ON CONFLICT (node_id,sensor_key) DO UPDATE SET driver_type=EXCLUDED.driver_type`, msg.NodeID, sensor.ID, sensor.Driver); err != nil {
					return err
				}
			}
			return nil
		})
	default:
		return errors.New("unsupported node message")
	}
}
