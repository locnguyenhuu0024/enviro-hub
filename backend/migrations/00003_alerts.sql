-- +goose Up
CREATE TABLE alert_rules (
    id bigserial PRIMARY KEY,
    seed_key text UNIQUE,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    enabled boolean NOT NULL DEFAULT true,
    node_id text NOT NULL CHECK (node_id ~ '^[a-z0-9][a-z0-9-]{2,62}$' AND node_id NOT LIKE 'svc-%'),
    sensor_key text CHECK (sensor_key ~ '^[a-z0-9_]{1,32}$'),
    metric_type_id bigint NOT NULL REFERENCES metric_types(id),
    operator text NOT NULL CHECK (operator IN ('gt', 'lt')),
    threshold double precision NOT NULL CHECK (threshold > '-Infinity' AND threshold < 'Infinity'),
    duration_sec integer NOT NULL CHECK (duration_sec BETWEEN 0 AND 604800),
    recovery_operator text NOT NULL CHECK (recovery_operator IN ('gt', 'lt')),
    recovery_threshold double precision NOT NULL CHECK (recovery_threshold > '-Infinity' AND recovery_threshold < 'Infinity'),
    recovery_duration_sec integer NOT NULL CHECK (recovery_duration_sec BETWEEN 0 AND 604800),
    cooldown_sec integer NOT NULL DEFAULT 600 CHECK (cooldown_sec BETWEEN 0 AND 86400),
    notify_telegram boolean NOT NULL DEFAULT true,
    version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (
        (operator = 'gt' AND recovery_operator = 'lt' AND recovery_threshold <= threshold) OR
        (operator = 'lt' AND recovery_operator = 'gt' AND recovery_threshold >= threshold)
    )
);

CREATE TABLE alert_events (
    id bigserial PRIMARY KEY,
    rule_id bigint REFERENCES alert_rules(id) ON DELETE SET NULL,
    rule_snapshot jsonb NOT NULL,
    node_id text NOT NULL,
    sensor_key text NOT NULL,
    metric_key text NOT NULL,
    unit text NOT NULL,
    state text NOT NULL CHECK (state IN ('firing', 'resolved')),
    triggered_at timestamptz NOT NULL,
    trigger_value double precision NOT NULL,
    trigger_effective_at timestamptz NOT NULL,
    resolved_at timestamptz,
    resolution text CHECK (resolution IN ('recovered', 'rule_disabled', 'rule_deleted', 'rule_changed', 'node_disabled')),
    resolve_value double precision,
    data_stale_since timestamptz,
    acknowledged_at timestamptz,
    revision integer NOT NULL DEFAULT 1 CHECK (revision > 0)
);
CREATE UNIQUE INDEX alert_events_firing_idx ON alert_events (rule_id, sensor_key) WHERE state = 'firing';
CREATE INDEX alert_events_page_idx ON alert_events (triggered_at DESC, id DESC);

CREATE TABLE alert_states (
    rule_id bigint NOT NULL REFERENCES alert_rules(id) ON DELETE CASCADE,
    sensor_id bigint NOT NULL REFERENCES sensors(id),
    state text NOT NULL CHECK (state IN ('normal', 'pending', 'firing', 'recovering', 'no_data')),
    since timestamptz NOT NULL,
    active_event_id bigint REFERENCES alert_events(id),
    last_value double precision,
    last_effective_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (rule_id, sensor_id)
);

CREATE TABLE notification_deliveries (
    id bigserial PRIMARY KEY,
    alert_event_id bigint REFERENCES alert_events(id),
    channel text NOT NULL CHECK (channel = 'telegram'),
    kind text NOT NULL CHECK (kind IN ('fired', 'resolved', 'data_stale', 'test')),
    status text NOT NULL CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'suppressed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz,
    CHECK ((alert_event_id IS NULL) = (kind = 'test')),
    UNIQUE (alert_event_id, channel, kind)
);

-- +goose Down
DROP TABLE notification_deliveries, alert_states, alert_events, alert_rules;
