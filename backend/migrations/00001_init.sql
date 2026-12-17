-- +goose Up
CREATE TABLE metric_types (
    id bigserial PRIMARY KEY,
    key text NOT NULL UNIQUE,
    canonical_unit text NOT NULL,
    data_type text NOT NULL CHECK (data_type IN ('numeric', 'boolean', 'text')),
    min_value double precision,
    max_value double precision,
    display_name text NOT NULL
);

CREATE TABLE nodes (
    node_id text PRIMARY KEY CHECK (node_id ~ '^[a-z0-9][a-z0-9-]{2,62}$' AND node_id NOT LIKE 'svc-%'),
    name text,
    hardware text,
    firmware_version text,
    capabilities jsonb NOT NULL DEFAULT '[]',
    sample_interval_sec integer NOT NULL DEFAULT 60 CHECK (sample_interval_sec BETWEEN 1 AND 86400),
    enabled boolean NOT NULL DEFAULT true,
    last_seen_at timestamptz,
    last_status text CHECK (last_status IN ('online', 'offline')),
    last_status_at timestamptz,
    current_boot_id text,
    max_boot_counter bigint,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sensors (
    id bigserial PRIMARY KEY,
    node_id text NOT NULL REFERENCES nodes(node_id),
    sensor_key text NOT NULL,
    driver_type text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (node_id, sensor_key)
);

CREATE TABLE telemetry_ingest_keys (
    node_id text NOT NULL REFERENCES nodes(node_id),
    boot_id text NOT NULL,
    boot_counter bigint NOT NULL,
    sequence bigint NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (node_id, boot_id, boot_counter, sequence)
);
CREATE INDEX telemetry_ingest_keys_received_idx ON telemetry_ingest_keys (received_at);

CREATE TABLE measurements (
    id bigserial PRIMARY KEY,
    sensor_id bigint NOT NULL REFERENCES sensors(id),
    metric_type_id bigint NOT NULL REFERENCES metric_types(id),
    boot_id text NOT NULL,
    boot_counter bigint NOT NULL,
    sequence bigint NOT NULL,
    measured_at timestamptz,
    received_at timestamptz NOT NULL DEFAULT now(),
    effective_at timestamptz GENERATED ALWAYS AS (COALESCE(measured_at, received_at)) STORED,
    time_quality text NOT NULL CHECK (time_quality IN ('synced', 'unsynced')),
    value_num double precision,
    value_bool boolean,
    value_text text,
    quality text NOT NULL CHECK (quality IN ('good', 'uncertain', 'out_of_range', 'sensor_error')),
    CHECK (num_nonnulls(value_num, value_bool, value_text) = CASE WHEN quality = 'sensor_error' THEN 0 ELSE 1 END),
    CONSTRAINT measurements_ingest_unique UNIQUE (sensor_id, metric_type_id, boot_id, boot_counter, sequence)
);
CREATE INDEX measurements_history_idx ON measurements (sensor_id, metric_type_id, effective_at, id);
CREATE INDEX measurements_ingest_idx ON measurements (boot_id, boot_counter, sequence, sensor_id);

CREATE TABLE latest_measurements (
    sensor_id bigint NOT NULL REFERENCES sensors(id),
    metric_type_id bigint NOT NULL REFERENCES metric_types(id),
    boot_id text NOT NULL,
    boot_counter bigint NOT NULL,
    sequence bigint NOT NULL,
    measured_at timestamptz,
    received_at timestamptz NOT NULL DEFAULT now(),
    effective_at timestamptz GENERATED ALWAYS AS (COALESCE(measured_at, received_at)) STORED,
    time_quality text NOT NULL CHECK (time_quality IN ('synced', 'unsynced')),
    value_num double precision,
    value_bool boolean,
    value_text text,
    quality text NOT NULL CHECK (quality IN ('good', 'uncertain', 'out_of_range', 'sensor_error')),
    CHECK (num_nonnulls(value_num, value_bool, value_text) = CASE WHEN quality = 'sensor_error' THEN 0 ELSE 1 END),
    PRIMARY KEY (sensor_id, metric_type_id)
);

-- +goose Down
DROP TABLE latest_measurements, measurements, telemetry_ingest_keys, sensors, nodes, metric_types;
