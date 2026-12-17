# Task 02 — Backend persistence, registry, ingest, CLI

Status: PASS
Agent Role: implementation_executor
Executor Class: E4
Target Model: gpt-6.2-sol
Target Effort: high
Target Route: gpt-6.2-sol / high
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase1-foundation-design.md`
Plan: `docs/agents/plans/2026-12-17-phase1-foundation.md`
Plan Steps: P02
Requirements: REQ-002, REQ-003, REQ-004, REQ-005
Acceptance Criteria: AC-002, AC-003, AC-004, AC-005

## 1. Dispatch Compliance

Dispatch per decision D-013: direct `codex exec` with explicit `--model` and `model_reasoning_effort` (CCB dispatch.py is not used because its path allowlist rejects required files). The coordinator performs the pre/post git status scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: high
Observed Effective Model: unavailable
Observed Effective Effort: unavailable

## 2. Objective

Implement backend module: config, goose migrations (schema spec §6 + metric seed), store with atomic ingest and ordering, registry with sensor auto-create, validation pipeline, paho MQTT subscriber, ingest-key pruning, CLI.

Done when: Unit + integration tests prove RED-002/003/004, EDGE-001..011/014..016 and GREEN-002; build gate PASS.

## 3. Preconditions

Predecessors: T01 = PASS
Required decisions: see decision ledger (D-001..D-012, C-001..C-006).
Environment: Go >= 1.23 on PATH; Docker running. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- backend/go.mod, backend/go.sum (new)
- `backend/cmd/server/**`
- `backend/internal/{config,protocol,registry,ingest,store,platform/db,platform/mqtt}/**`
- `backend/migrations/**`
- `go.work (only via `go work use ./backend`)`

New configuration files in this list are authorized under D-002 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file, `.env`, or files under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope or change contracts defined in the spec/OpenAPI/schemas;
- add dependencies other than those in D-010 (plus those explicitly named in this task);
- commit, stage, push or alter Git state.

## 6. Executor Contract

1. Module `github.com/locnguyenhuu0024/enviro-hub/backend`; depend on protocol module via go.work (+ replace directive `../protocol` in go.mod so Docker builds work).
2. Migrations 0001_init.sql, 0002_seed_metric_types.sql per spec §6; seed must equal protocol/metric_types.json (add a test asserting equality).
3. store.Ingest(ctx, msg) in one tx: insert ingest key ON CONFLICT DO NOTHING -> duplicate => rollback/return ErrDuplicate; upsert sensors; insert measurements; regression check vs nodes.max_boot_counter (REQ-004/C-006); upsert latest with WHERE (EXCLUDED.boot_counter, EXCLUDED.sequence) > (latest_measurements.boot_counter, latest_measurements.sequence); update nodes.last_seen_at, max_boot_counter=GREATEST.
4. Ingest pipeline order: size>8192 reject -> topic parse -> protocol.Validate -> semantic checks REQ-003 -> store. Rejection reasons as typed constants; counters via atomic map; slog structured log without payload secrets.
5. health -> sensor `_node` metrics rssi/uptime/free_heap. Metadata -> update node fields + sensors. Status -> last_status. Heartbeat -> last_seen_at.
6. MQTT: paho, client id svc-backend, CleanSession false, AutoReconnect, SetAutoAckDisabled(true); ack after commit or rejection, not after store error.
7. Pruning goroutine hourly deleting ingest keys received_at < now()-7 days.
8. CLI (stdlib flag subcommands): serve | migrate up|down|status | node add <id> [--name --hardware --interval] | node disable <id> | node list | node reset-epoch <id> (sets max_boot_counter NULL and deletes latest rows of that node). `serve` must NOT run migrations.
9. Config from env per spec §9; MQTT_PASSWORD_FILE preferred over MQTT_PASSWORD.

Invariants: INV-001..INV-008 as applicable. Do not invent missing semantics; return BLOCKED with evidence.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned: install Go/Docker; create `.env` from `.env.example` (spec §17).
Discovered additional action during execution: report in the same schema.

## 8. Tests

- See plan §7 (P02).

## 9. Mandatory Verification

### RED
Scenario/method: Write integration tests (build tag integration, testcontainers postgres:17-alpine) for duplicate (RED-002), out-of-order (RED-003), each rejection reason (RED-004 unit-level with fake store asserting zero store calls + counter), regression (EDGE-016); observe them failing against unimplemented store/pipeline.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: `cd backend && go test ./... && go test -tags integration ./...`; expected PASS incl. GREEN-002 typed values in measurements and latest.
Actual: PENDING
Status: PENDING

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd backend && go build ./... && go vet ./...`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, scope must be exceeded, or toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Attempts: 2 (1 BLOCKED: valid finding on measurements uniqueness vs regression -> C-009, and sandbox Docker access -> C-010; 2 COMPLETED).
Scope: PASS — 18 files under backend/ (excluding httpapi/liveness/Dockerfile) + go.work `./backend`.
Acceptance: AC-002..AC-005 PASS — integration tests TestDuplicateMessage, TestOutOfOrderAndReboot, TestRegression, TestMetricSeed, TestTelemetryTypedValues, TestAtomicRollbackAndRetry, TestRegistryMessages, TestPrunePreservesHistory; unit TestRejectionReasons (16 cases, zero store writes).
Code review: DDL matches spec §6 + C-009; single-tx ingest with ingest-key ON CONFLICT, row lock on node, latest upsert guarded by (boot_counter, sequence) tuple compare, regression skips latest; GREATEST handles NULL max; paho auto-ack disabled, ack after commit/reject; 8 KiB cap before parse; serve does not migrate. Extra (accepted, within INV-001): history-based replay detection after ingest-key pruning.
RED evidence: executor observed integration+unit tests failing against stubs (exit 1).
GREEN evidence: coordinator rerun `go test -count=1 ./...` and `go test -count=1 -tags integration ./...` against disposable PostgreSQL 17 -> ok.
Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/high, D-013). Parent route inheritance: NO.
Task buildability gate: PASS — coordinator rerun `cd backend && go build ./... && go vet ./...` exit 0.
Verdict: PASS

## 12. Coordinator Clarifications (pre-dispatch; precedence: decision ledger > spec > this section > task body > plan)

Message handling per topic suffix (all kinds: size cap, topic parse, `protocol.Validate`, topic node_id == payload node_id, node known and enabled; otherwise reject with reason, ack, no DB write):
- `telemetry`: full REQ-002..004 pipeline.
- `heartbeat`: update `nodes.last_seen_at` = server now and `current_boot_id`; no ingest key, no measurement rows.
- `status`: update `last_status`, `last_status_at` = server now. `online` does not change last_seen_at.
- `metadata`: update hardware, firmware_version, capabilities (jsonb), sample_interval_sec, current_boot_id; upsert sensors (`id` -> sensor_key, `driver` -> driver_type). Does not change max_boot_counter.
- Reserved suffixes (`config/set`, `config/reported`, `commands`, `commands/ack`, `events`) and unknown suffixes: ignore (ack, debug log, no counter).

Semantic validation (telemetry, after schema):
- metric `type` must exist in registry; `unit` must equal canonical_unit; non-null `value` JSON type must match data_type (numeric -> number, boolean -> bool, text -> string); NaN/Inf impossible in JSON but reject any non-finite parsed number defensively; duplicate (sensor_id,type) pair -> reject; sensor_id `_node` in metrics -> reject; synced timestamp > server now + 5 min -> reject.
- Registry min/max are informational: out-of-range values are NOT rejected; stored with node-provided quality.
- Rejection reasons (stable constants and counter keys): `payload_too_large`, `bad_topic`, `schema_invalid`, `node_mismatch`, `unknown_node`, `node_disabled`, `unknown_metric`, `unit_mismatch`, `value_type_mismatch`, `duplicate_metric`, `reserved_sensor`, `future_timestamp`. Other counters: `duplicate_message`, `store_error`, `accepted`, `boot_counter_regression`.
- Counters: in-memory `ingest.Stats` with `Inc(key string)` and `Snapshot() map[string]uint64`; logged every 60 s at info level in `serve`. Not exposed over HTTP in Phase 1.

Health: `health.rssi` -> metric `rssi` (dBm), `health.uptime_sec` -> metric `uptime` (s), `health.free_heap` -> metric `free_heap` (By); sensor_key `_node`, driver_type `firmware`; same boot_counter/sequence/measured_at/time_quality as the message; quality `good`. Unknown health properties ignored. Health rows follow the same latest ordering rule.

Persistence details:
- Sensors are auto-created (driver `unknown` when first seen in telemetry; metadata driver overwrites `unknown`).
- `measured_at` = payload timestamp when synced, NULL when unsynced; `received_at` = server time at ingest; `time_quality` stored per row.
- Regression rule (C-006): if `nodes.max_boot_counter` is not NULL and incoming boot_counter < it: insert ingest key and measurements, do NOT touch latest, increment `boot_counter_regression`, warn log. Otherwise `max_boot_counter = GREATEST(COALESCE(max_boot_counter, 0), incoming)`.
- `node reset-epoch <id>`: set max_boot_counter NULL and delete that node's latest_measurements rows (history kept).
- `node add` on existing id -> error exit 1; `node add` validates id with the protocol node_id rules (incl. `svc-` reserved). `node list` prints tab-separated `node_id<TAB>enabled<TAB>last_seen_at(RFC3339 or -)`.
- Migration files: `backend/migrations/00001_init.sql`, `00002_seed_metric_types.sql` (goose annotations, embedded via `//go:embed migrations/*.sql` in a `backend/migrations` Go package). A test asserts the seeded metric_types rows equal `protocol.MetricTypes()`.
- Env/config: `DATABASE_URL` (required), `MQTT_URL` (default `tcp://127.0.0.1:1883`), `MQTT_USERNAME` (default `svc-backend`), `MQTT_PASSWORD_FILE` (preferred) or `MQTT_PASSWORD`, `LOG_LEVEL` (default info). `API_TOKEN`/`HTTP_ADDR` belong to T03; `serve` in T02 runs ingest only.
- Module wiring: backend go.mod uses `replace github.com/locnguyenhuu0024/enviro-hub/protocol => ../protocol`; add `./backend` to go.work via `go work use ./backend`.

Testing:
- Unit tests (no Docker): pipeline rejection reasons with a fake store asserting zero store calls; topic parsing; semantic checks.
- Integration tests: build tag `integration`, testcontainers-go postgres module with image `postgres:17-alpine` (already pulled), migrations applied via goose in test setup. Docker Desktop is running; docker CLI is at `C:\Users\Loc\AppData\Local\Programs\DockerDesktop\resources\bin` (on PATH). If the sandbox cannot reach the Docker engine, finish implementation and unit tests, run the build gate, and return BLOCKED with blocker prefix `BLOCKED_ENVIRONMENT: docker` so the coordinator can run integration tests.
- RED for integration scenarios: write the integration tests first against a store stub that returns nil/no-ops (or before implementing the SQL), observe failure, then implement.
- MQTT client wiring is not tested against a broker in T02 (T05 system test); keep the handler a pure function `HandleMessage(ctx, topic string, payload []byte) error` callable from tests.

Executor discretion: internal package APIs, SQL text, logging field names, test helper structure. For implementation-internal gaps choose the simplest option and record it in a report check instead of returning BLOCKED.

## 13. Coordinator Clarifications — revision 2 (after attempt 1 BLOCKED)

- C-009: add `boot_id` to `measurements` and `latest_measurements`; measurements UNIQUE is `(sensor_id, metric_type_id, boot_id, boot_counter, sequence)`. Ingest key PK unchanged `(node_id, boot_id, boot_counter, sequence)`. Latest ordering unchanged `(boot_counter, sequence)`; after `reset-epoch` the next message updates latest regardless of ordering.
- C-010: integration tests read `TEST_DATABASE_URL` (already set in your environment; it is an admin URL to a disposable localhost PostgreSQL 17 — do not print it). For each test (or test package), create a uniquely named database (`CREATE DATABASE envirohub_t_<random>`), run goose migrations into it, and drop it afterwards. When `TEST_DATABASE_URL` is unset, fall back to testcontainers-go postgres module. The Docker CLI is not usable from your sandbox; do not try to reach Docker.
- Run integration tests with `go test -tags integration ./...` from `backend/`.
