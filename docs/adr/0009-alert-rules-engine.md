# ADR 0009 - Alert rules and engine

PostgreSQL stores alert rules, per-sensor states, historical events and a Telegram
delivery outbox. A rule names the node and optionally a sensor key. A null sensor
key applies to every sensor on the node that reports the selected metric. The
seed can be installed before node provisioning. API writes require a provisioned
node. The seed targets humidity from `drybox-001/dht11` with a 600-second cooldown.

Rule thresholds must be finite, the metric must be numeric, and trigger and
recovery durations range from 0 to 604800 seconds. Cooldown ranges from 0 to
86400 seconds and defaults to 600. Recovery uses the opposite operator. With a
`gt` trigger, its threshold must be less than or equal to the trigger threshold.
With an `lt` trigger, it must be greater than or equal to it. Equality is allowed
because both comparisons are strict. The API validates inputs before writing.
Database checks enforce the structural limits and hysteresis constraint.

Rule updates replace the input and increment the version. A stale version
returns HTTP 409. Disabling or deleting a rule resolves its firing events in the
same transaction. Events retain their rule snapshot when a rule is deleted. The
database allows at most one firing event per rule and sensor. Acknowledging a
firing event records the acknowledgement time without resolving it. Repeated
acknowledgements and acknowledgements of resolved events preserve the event.

The API exposes metric metadata and aggregates numeric measurements into
epoch-aligned buckets per sensor. Sensor errors contribute only to the bucket's
error count. The Telegram test route queues a pending delivery when configured.
Credentials stay in process configuration.

The engine evaluates a node after committed ingest and rescans all rules every
15 seconds. It rebuilds each dwell run from stored samples in effective-time order.
The newest valid sample's receipt time determines freshness. Sensor errors and
gaps longer than three sample intervals break runs. Late samples can fill a firing
run. Recovery requires a fresh run of readings received in order after the event
opened. An event that loses fresh data stays open and queues one stale delivery.
Restarting the engine reloads the persisted state and open event before evaluating.

Each evaluation commits event and state changes with their outbox entries.
Transition callbacks run after commit. Threshold and duration changes preserve the
open event. Moving a rule to another series resolves its old events in the rule
update transaction. Scope changes, disables, and deletes resolve in-app only.

The Telegram worker polls the outbox every five seconds and on wake. A claim
leases a row for delivery and can be reclaimed after a worker exits. A crash
between Telegram's acceptance and the database update can produce a duplicate.
The worker honors rate limits and backs off on transient failures. When Telegram
is unavailable by configuration, deliveries are recorded as suppressed. The
outbox stores error codes and the transition data needed to render Vietnamese
messages using the Asia/Ho_Chi_Minh time zone.
