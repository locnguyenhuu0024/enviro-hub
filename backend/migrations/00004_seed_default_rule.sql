-- +goose Up
INSERT INTO alert_rules
    (seed_key, name, node_id, sensor_key, metric_type_id, operator, threshold, duration_sec,
     recovery_operator, recovery_threshold, recovery_duration_sec, cooldown_sec, notify_telegram)
VALUES ('drybox-001-dht11-humidity', 'Drybox humidity', 'drybox-001', 'dht11',
        (SELECT id FROM metric_types WHERE key = 'humidity'), 'gt', 30, 3600, 'lt', 28, 600, 600, true)
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM alert_rules WHERE seed_key = 'drybox-001-dht11-humidity';
