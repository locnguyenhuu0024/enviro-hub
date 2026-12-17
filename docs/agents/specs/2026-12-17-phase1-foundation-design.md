# Design Specification: Phase 1 Foundation

Status: READY_FOR_PLAN
Date: 2026-12-17
Tier: L
Decision Ledger: `docs/agents/decisions/2026-12-17-phase1-foundation-decisions.md`

## 1. Objective

Requested outcome:
- A runnable self-hosted telemetry vertical slice: simulated nodes → Mosquitto (per-node auth/ACL) → Go backend ingest → PostgreSQL → REST API, started with Docker Compose.

Success conditions:
- AC-001…AC-012 pass with recorded RED→GREEN evidence; Compose stack starts from documented steps; backup/restore is tested.

## 2. Current State

### Observed Facts

| ID | Source | Location | Observation |
|---|---|---|---|
| OBS-001 | repository tree | root | Only design docs and governance exist; no source code, no `.gitignore`. |
| OBS-002 | `docs/architecture.md` | §6 | MQTT prefix `env/v1/nodes/{id}/`; dedup by node_id+boot_id+sequence; late data must not overwrite latest. |
| OBS-003 | `docs/architecture.md` | §7 | Table list (nodes, sensors, metric_types, measurements, latest_measurements, telemetry_ingest_keys, device_credentials …). |
| OBS-004 | `docs/architecture.md` | §11 | Monorepo layout `backend/`, `protocol/`, `infrastructure/`, `tools/node-simulator/`. |
| OBS-005 | `docs/smart-drybox.md` | — | First real node `drybox-001`: AHT20 inside, DHT11 outside, temperature+humidity, health rssi/free_heap/uptime, 60 s interval. |
| OBS-006 | local toolchain | PATH | Go, Docker, PlatformIO absent; Python 3.12, Flutter, Codex CLI present. |

## 3. Scope

### In Scope
- ADRs for D-005…D-012 and C-001…C-006.
- `protocol/`: JSON Schemas v1 (telemetry, heartbeat, status, metadata), metric registry seed, `mqtt-topics.md`, `openapi.yaml`, golden valid/invalid fixtures, Go embed package.
- `backend/`: config, migrations, registry, ingest pipeline, MQTT subscriber, REST API, liveness, CLI (`serve`, `migrate up`, `node add|disable|reset-epoch|list`).
- `tools/node-simulator/`: Go CLI with scenarios.
- `infrastructure/`: Compose, Mosquitto config/ACL, Dockerfile, provisioning/backup/restore/E2E scripts, run guide.
- Root `.gitignore`, `.gitattributes`, `.env.example`, `go.work`.

### Out of Scope
Firmware, Flutter, alert rules/notifications, camera/media, printer, JWT/users, TLS, aggregates/raw retention, Nginx (optional profile only if trivial — not required), OTA, commands/config/set handling (ACL only).

## 4. Clarifications and Decisions

Open questions: N/A. Resolved decisions: D-001…D-012. Coordinator technical choices: C-001…C-006.

## 5. Requirements

### REQ-001 — Protocol contract v1
The system MUST define JSON Schema (draft 2020-12) files for `telemetry`, `heartbeat`, `status`, `metadata` under `protocol/schemas/`, a metric registry seed, topic doc and OpenAPI 3.1 contract, and expose the schemas to Go via `protocol` module `embed`.
Telemetry envelope: `schema_version` const 1; `node_id` `^[a-z0-9][a-z0-9-]{2,62}$` and not prefixed `svc-`; `boot_id` `^[A-Za-z0-9]{4,32}$`; `boot_counter` integer 0..4294967295; `sequence` integer 0..4294967295; `time_quality` `synced|unsynced`; `timestamp` RFC3339 UTC with `Z`, required iff synced, forbidden iff unsynced; `metrics` 1..32 items `{sensor_id ^[a-z0-9_]{1,32}$, type, value number|boolean|string|null, unit, quality good|uncertain|out_of_range|sensor_error}`; optional `health {rssi, uptime_sec, free_heap}` (additional properties allowed in health only); `additionalProperties:false` elsewhere.
Heartbeat: `{schema_version, node_id, boot_id, boot_counter, uptime_sec, time_quality, timestamp?}`. Status (retained/LWT): `{schema_version, node_id, state online|offline, boot_id?, reason?}`. Metadata (retained): `{schema_version, node_id, boot_id, boot_counter, hardware, firmware_version, capabilities[], sample_interval_sec 1..86400, sensors[{id, driver, metrics[]}]}`.
Failure behavior: fixtures under `protocol/fixtures/invalid/` must each fail validation for one documented reason.

### REQ-002 — Persistence and dedup
The system MUST persist each accepted telemetry message atomically: insert ingest key `(node_id, boot_id, boot_counter, sequence)`; if it already exists, drop the message (duplicate counter) with no other writes; otherwise insert all measurements and upsert latest, in one transaction. `telemetry_ingest_keys` older than 7 days are pruned by a periodic job (D-012).

### REQ-003 — Validation and rejection
Before any DB write the backend MUST reject a message when: payload > 8 KiB (before parse); invalid JSON/schema; topic node_id ≠ payload node_id; node unknown or disabled; any metric type not in registry; unit ≠ canonical unit; value type ≠ registry data type; `quality=sensor_error` with non-null value; non-sensor_error with null value; duplicate `(sensor_id,type)` in one message; NaN/Inf; timestamp > now + 5 min. Whole message is rejected (D-006); a rejection counter by reason is incremented and a structured log line written; no row is written; ingestion of subsequent messages continues.

### REQ-004 — Latest ordering
`latest_measurements` for `(sensor, metric_type)` MUST update only when the incoming `(boot_counter, sequence)` is lexicographically greater than the stored pair. If incoming `boot_counter` < node's `max_boot_counter`, history is stored, latest is not updated, a `boot_counter_regression` warning is logged (C-006). `server node reset-epoch <id>` clears the stored ordering for that node so the next message updates latest.

### REQ-005 — Registry
Nodes exist only via `server node add <node_id> [--name --hardware --interval]`; `node disable` marks disabled; `node list` prints nodes. Sensors for known enabled nodes are auto-created from metadata (`sensors[].id`, driver) or first telemetry (`sensor_id`, driver `unknown`). Metadata updates node hardware, firmware_version, capabilities, sample_interval_sec, current boot info. `health` fields are stored as measurements of metric types `rssi`, `uptime`, `free_heap` under reserved sensor `_node`. Metric types are seeded by migration from architecture §3 with C-001 units.

### REQ-006 — Liveness
Status derived by pure function from `last_seen_at`, `sample_interval_sec` (default 60), last status message, and now: `offline` if last status=offline received after last_seen, or now − last_seen ≥ 10×interval, or never seen; else `stale` if ≥ 3×interval; else `online`. Telemetry and heartbeat update `last_seen_at`; status=online updates status.

### REQ-007 — REST API
All `/api/v1/*` require `Authorization: Bearer <API_TOKEN>` (constant-time compare); missing/wrong → 401 problem+json. `/healthz` (process alive) and `/readyz` (DB ping + MQTT connected) are unauthenticated. Endpoints:
- `GET /api/v1/devices?status=&limit=(1..200,default 50)&cursor=` → nodes with liveness.
- `GET /api/v1/devices/{id}` → node, sensors, liveness `{state, last_seen_at, stale_after_sec, offline_after_sec}`; 404 if unknown.
- `GET /api/v1/devices/{id}/latest` → per sensor+metric: value, unit, quality, measured_at, received_at, time_quality, boot_counter, sequence.
- `GET /api/v1/devices/{id}/history?metric=(required)&sensor_id=&from=&to=&limit=(1..5000,default 500)&cursor=` → ascending by `(effective_at,id)`, half-open `[from,to)`, RFC3339 ending `Z`, range ≤ 31 days, default last 24 h; keyset cursor opaque base64.
Errors: `application/problem+json`; 400 invalid params, 404 unknown device. The OpenAPI file is the contract.

Wire format (C-007), all JSON `application/json`, timestamps RFC3339 UTC `Z`, nullable fields present with `null`:
- `Liveness`: `{state: "online"|"stale"|"offline", last_seen_at: string|null, stale_after_sec: int, offline_after_sec: int}`.
- `DeviceSummary`: `{node_id, name: string|null, hardware: string|null, firmware_version: string|null, enabled: bool, liveness: Liveness}`.
- `DeviceDetail`: DeviceSummary + `{capabilities: string[], sample_interval_sec: int, created_at, sensors: [{sensor_id, driver: string}]}`.
- `GET /devices` → `{items: DeviceSummary[], next_cursor: string|null}`.
- `GET /devices/{id}` → `DeviceDetail`.
- `GET /devices/{id}/latest` → `{node_id, items: [{sensor_id, metric, value: number|boolean|string|null, unit, quality, measured_at: string|null, received_at, time_quality, boot_counter, sequence}]}` ordered by sensor_id, metric.
- `GET /devices/{id}/history` → `{node_id, metric, sensor_id: string|null, from, to, items: [{sensor_id, value, unit, quality, measured_at: string|null, received_at, effective_at, time_quality, boot_counter, sequence}], next_cursor: string|null}`.
- Problem: RFC 9457 `{type: "about:blank", title, status, detail}`.
- `/healthz` → 200 `{status: "ok"}`; `/readyz` → 200/503 `{status: "ready"|"not_ready", checks: {database: bool, mqtt: bool}}`.
- `next_cursor` is `null` when no further page exists. Locations are not exposed in Phase 1.

### REQ-008 — Node simulator
`tools/node-simulator` CLI: `--broker`, `--cred-dir` (one `<node_id>.env` per node with `MQTT_USERNAME`/`MQTT_PASSWORD`), `--nodes N`, `--prefix sim-`, `--interval`, `--metrics temperature,humidity`, `--seed`, `--duration`, `--scenario normal|duplicate|out_of_order|reboot|unsynced_clock|sensor_error|malformed|oversize|topic_mismatch|burst_replay|boot_regression`. Publishes metadata (retained), status online (retained) with LWT offline, telemetry QoS1 and heartbeat. Must not import `backend/internal`; its generated payloads are validated against `protocol` schemas in its tests (except intentionally invalid scenarios, which must fail).

### REQ-009 — Infrastructure
Compose (`infrastructure/docker-compose.yml`) with `mosquitto` (eclipse-mosquitto:2.0, `allow_anonymous false`, password_file in named volume, ACL, `max_packet_size 16384`, persistence, bound to `${MQTT_BIND_ADDR:-127.0.0.1}:1883`), `postgres` (17-alpine, no host port, internal network, healthcheck), `migrate` (one-shot backend image `migrate up`), `backend` (`127.0.0.1:8080`, depends on healthy services and completed migrate, `/healthz` healthcheck), restart `unless-stopped`, named volumes. Secrets via `.env` (gitignored) with `.env.example` placeholders. Scripts: `provision-node.sh`, `revoke-node.sh` (mosquitto_passwd in container, HUP, backend CLI, writes `secrets/nodes/<id>.env`), `backup.sh` (`pg_dump -Fc` inside container to `backups` volume), `test-restore.sh` (restore into scratch DB, compare row counts and max(received_at), drop), `e2e.sh`. `infrastructure/README.md` run guide.

### REQ-010 — Secret hygiene
No secret committed; `.gitignore` covers `.env`, `*.env` except `.env.example`, `secrets/`, `backups/`, `*.dump`, `*.pem`, `*.key`; `.gitattributes` forces LF for `*.sh`, `*.conf`, `acl`, `*.sql`. Logs never print passwords/tokens.

## 6. Data Contract

| Table | Key columns | Constraints |
|---|---|---|
| metric_types | id, key UNIQUE, canonical_unit, data_type numeric/boolean/text, min_value, max_value, display_name | seeded |
| nodes | node_id PK text, name, hardware, firmware_version, capabilities jsonb, sample_interval_sec int default 60, enabled bool, last_seen_at, last_status, last_status_at, current_boot_id, max_boot_counter bigint NULL, created_at | node_id regex CHECK |
| sensors | id bigserial, node_id FK, sensor_key, driver_type, created_at | UNIQUE(node_id,sensor_key) |
| telemetry_ingest_keys | node_id, boot_id, boot_counter, sequence, received_at | PK(node_id,boot_id,boot_counter,sequence) |
| measurements | id bigserial, sensor_id FK, metric_type_id FK, boot_id, boot_counter, sequence, measured_at NULL, received_at NOT NULL default now, effective_at generated `COALESCE(measured_at,received_at)` stored, time_quality, value_num double, value_bool, value_text, quality | CHECK at most one value column non-null; sensor_error ⇒ all null; non-error ⇒ exactly one non-null. UNIQUE(sensor_id,metric_type_id,boot_id,boot_counter,sequence) (C-009). INDEX(sensor_id,metric_type_id,effective_at,id) |
| latest_measurements | PK(sensor_id,metric_type_id), same value/ordering columns | updated only per REQ-004 |

Timezone: all timestamps `timestamptz`, API UTC `Z`. Worked example: messages (bc=3,seq=10) then (bc=3,seq=9) → latest keeps seq 10, history has 2 rows per metric. Then (bc=4,seq=0) → latest updates to bc=4/seq=0.

## 7. Cross-Layer Mapping

| Semantic | Payload | DB | API |
|---|---|---|---|
| metric value | `metrics[].value` | value_num/bool/text by data_type | `value` (typed JSON) |
| measured time | `timestamp` (synced only) | measured_at (NULL if unsynced) | `measured_at` (null allowed) |
| server time | — | received_at | `received_at` |
| order | `boot_counter`,`sequence` | same columns | `boot_counter`,`sequence` |
| quality | `quality` | quality | `quality` |

## 8. Proposed Design

```text
MQTT (paho, QoS1, sub env/v1/nodes/+/+) -> size check -> topic parse -> JSON schema
 -> semantic checks (registry, units, types, node enabled) -> store.Ingest tx
 -> counters/log ; HTTP (net/http mux) -> auth middleware -> store queries -> JSON
```
Packages: `backend/cmd/server`, `internal/config`, `internal/protocol` (thin wrapper over `protocol` module validator), `internal/registry`, `internal/ingest`, `internal/store`, `internal/liveness`, `internal/httpapi`, `internal/platform/{db,mqtt}`, `migrations/` (goose embed). Backend MQTT client ID `svc-backend`, clean session false, auto-reconnect with backoff.

## 9. Interfaces and Contracts

Public API: `protocol/openapi.yaml` per REQ-007. MQTT: `protocol/mqtt-topics.md` + schemas. CLI per REQ-005/REQ-008. Env vars (backend): `DATABASE_URL`, `MQTT_URL`, `MQTT_USERNAME`, `MQTT_PASSWORD_FILE` or `MQTT_PASSWORD`, `API_TOKEN`, `HTTP_ADDR` (default `:8080`), `LOG_LEVEL`. Authorization: REQ-007 bearer token; MQTT ACL per REQ-009.

## 10. Invariants

- INV-001: `(node_id, boot_id, boot_counter, sequence)` is persisted at most once.
- INV-002: latest never moves backwards in `(boot_counter, sequence)` order.
- INV-003: a sensor error is never stored as a number/zero.
- INV-004: every measurement has server `received_at`.
- INV-005: one invalid message never stops ingestion of later messages.
- INV-006: stored units are canonical.
- INV-007: missing/stale data is never reported as online.
- INV-008: no secret value appears in repository files or logs.

## 11. Edge Cases

EDGE-001 QoS1 redelivery → dropped as duplicate. EDGE-002 older sequence after newer → history yes, latest no. EDGE-003 reboot (bc+1, seq 0) → latest updates. EDGE-004 unsynced backlog → measured_at NULL, ordered by bc/seq. EDGE-005 sensor_error null value → stored null with quality. EDGE-006 duplicate sensor/type in message → reject. EDGE-007 unknown type / wrong unit → reject. EDGE-008 topic/payload node mismatch → reject. EDGE-009 >8 KiB → reject before parse. EDGE-010 unknown/disabled node → reject. EDGE-011 timestamp > now+5 min → reject. EDGE-012 LWT offline then late telemetry → offline until newer telemetry updates last_seen after the status time. EDGE-013 never seen → offline. EDGE-014 DB error mid-transaction → rollback, no partial rows, `store_error` counter + log; the client uses `SetAutoAckDisabled(true)` and acks only after commit or after a validation rejection, so a store-failed message may be redelivered on reconnect and is then deduplicated. EDGE-015 NaN/Inf → reject. EDGE-016 boot_counter regression → C-006.

## 12. Failure Semantics

| Failure | Response | Allowed | Forbidden |
|---|---|---|---|
| Invalid message | counter+log | none | any DB row |
| DB unavailable | `/readyz` 503, ingest error counter | log | partial rows |
| MQTT disconnect | auto-reconnect, `/readyz` 503 | — | crash |
| Bad API params | 400 problem+json | — | 500 |

## 13. RED / GREEN Behavioral Contract

- RED-001: invalid fixtures (each) fail schema validation; GREEN-001: valid fixtures pass.
- RED-002: duplicate publish → 1 ingest key, measurement rows = metrics count once; RED-003: seq 9 after seq 10 → latest still 10; RED-004: each REQ-003 rejection → 0 rows, counter +1; GREEN-002: valid message → rows in measurements and latest with correct typed values.
- RED-005: API without/with wrong token → 401; RED-006: history `from` without `Z` → 400; GREEN-003: latest/history return expected values for seeded data.
- RED-007: liveness at 3×/10× interval and post-LWT → stale/offline; GREEN-004: fresh data → online.
- RED-008: simulator `malformed|oversize|topic_mismatch` payloads fail schema/size; GREEN-005: `normal` payloads validate.
- RED-009: cross-node publish and anonymous connect rejected by broker; GREEN-006: simulator → stack → API shows latest for 3 nodes; restore check passes.

## 14. Performance Contract

N/A — no performance claim in Phase 1 (roadmap §5: no claims before measurement).

## 15. Compatibility

Greenfield. Schema v1 is frozen after approval; future changes bump `schema_version`.

## 16. Security and Permissions

Per-node MQTT credential, ACL `env/v1/nodes/%u/...`; backend `svc-backend` reads all node topics. API bearer token. Broker bound to localhost by default; LAN bind is an operator choice. TLS deferred (D-009).

## 17. Protected Configuration / Environment Actions

Agents create new config files under D-002. User-owned actions (reported, not executed by agents):
- Target: `.env` at repo root (copy of `.env.example`). Content: `POSTGRES_PASSWORD=<SET_BY_USER>`, `MQTT_BACKEND_PASSWORD=<SET_BY_USER>`, `API_TOKEN=<SET_BY_USER>`, `MQTT_BIND_ADDR=127.0.0.1`. Scope: local dev and server. Reason: REQ-009. Validation: `docker compose -f infrastructure/docker-compose.yml --env-file .env config -q`. Blocks E2E verification until applied: YES (the executor may use throwaway test values in test overlays only).
- Install Go ≥ 1.23 and Docker Desktop (D-003). Blocks all verification: YES.

## 18. Rollout / Rollback

Greenfield on a feature branch; rollback = discard branch. Data rollback = goose down for migrations (only before production data).

## 19. Acceptance Criteria

- AC-001: All valid fixtures pass and every invalid fixture fails the schema/semantic validator (REQ-001).
- AC-002: Duplicate message produces no extra rows (REQ-002).
- AC-003: Each REQ-003 rejection reason writes no rows and increments its counter (REQ-003).
- AC-004: Latest ordering obeys REQ-004 including reboot and regression (REQ-004).
- AC-005: `node add` + metadata/telemetry auto-creates sensors; unknown node rejected (REQ-005).
- AC-006: Liveness states match REQ-006 thresholds (REQ-006).
- AC-007: API endpoints conform to OpenAPI, auth 401, param 400, 404 (REQ-007).
- AC-008: Simulator scenarios produce expected valid/invalid payloads (REQ-008).
- AC-009: `docker compose up` brings the stack healthy; broker rejects anonymous and cross-node publish (REQ-009).
- AC-010: E2E: simulator 3 nodes → API latest shows data; restart keeps data (REQ-009).
- AC-011: backup + test-restore succeeds with matching counts (REQ-009).
- AC-012: No secrets in repo; `.gitignore` rules present (REQ-010).

## 20. Requirement Traceability

| REQ | AC | RED/GREEN | Task |
|---|---|---|---|
| REQ-001 | AC-001 | RED-001/GREEN-001 | T01 |
| REQ-002..005 | AC-002..005 | RED-002..004/GREEN-002 | T02 |
| REQ-006, 007 | AC-006, 007 | RED-005..007/GREEN-003..004 | T03 |
| REQ-008 | AC-008 | RED-008/GREEN-005 | T04 |
| REQ-009, 010 | AC-009..012 | RED-009/GREEN-006 | T05 |

## 21. Completion Gate

- [x] no unresolved material question
- [x] no silent assumption (C-* listed for approval)
- [x] requirements/contracts unambiguous
- [x] edge/failure semantics defined
- [x] RED/GREEN expected outcomes independently derived
- [x] acceptance criteria complete
- [x] traceability complete
- [x] protected configuration contents were not read
- [x] external actions specified

## Appendix A — Exhaustive protocol v1 field contract (C-008)

This appendix is authoritative and complete for T01 schemas, topic doc and fixtures. Regex dialect: Go RE2 (no lookahead). Timestamps: `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$` (plus `format: date-time`).

Common definitions:
- `schema_version`: integer, const 1, required on every kind.
- `node_id`: string, pattern `^[a-z0-9][a-z0-9-]{2,62}$` AND `not: {pattern: "^svc-"}`, required on every kind.
- `boot_id`: string, pattern `^[A-Za-z0-9]{4,32}$`.
- `boot_counter`, `sequence`: integer, 0..4294967295.
- `time_quality`: enum `synced|unsynced`; `timestamp` required when `synced`, must be absent when `unsynced` (if/then/else).
- Top-level objects: `additionalProperties: false`.

| Kind | Topic suffix | Publisher QoS | Retain | Required | Optional |
|---|---|---|---|---|---|
| telemetry | `telemetry` | 1 | no | schema_version, node_id, boot_id, boot_counter, sequence, time_quality, metrics | timestamp (iff synced), health |
| heartbeat | `heartbeat` | 0 | no | schema_version, node_id, boot_id, boot_counter, uptime_sec, time_quality | timestamp (iff synced) |
| status | `status` | 1 | yes (also the LWT payload with `state: offline`, QoS 1, retained) | schema_version, node_id, state | boot_id, reason |
| metadata | `metadata` | 1 | yes | schema_version, node_id, boot_id, boot_counter, hardware, firmware_version, capabilities, sample_interval_sec, sensors | — |

Backend subscribes to `env/v1/nodes/+/+` at QoS 1. Topics `config/set`, `config/reported`, `commands`, `commands/ack`, `events` are reserved in v1 (documented, no schema, ignored by backend).

Field details:
- `metrics`: array, minItems 1, maxItems 32; item object `additionalProperties:false`, all five required:
  - `sensor_id`: `^[a-z0-9_]{1,32}$` (note `_node` is reserved for server-side health storage and is rejected semantically in T02, not in schema);
  - `type`: `^[a-z0-9_]{1,32}$` (registry membership checked in T02);
  - `value`: number | boolean | string (maxLength 256) | null;
  - `unit`: string, minLength 1, maxLength 16;
  - `quality`: enum `good|uncertain|out_of_range|sensor_error`;
  - schema rule: if `quality = sensor_error` then `value` must be null; else `value` must not be null.
- `health` (telemetry, optional): object, minProperties 1, `additionalProperties: true`; known optional properties: `rssi` integer −127..0; `uptime_sec` integer 0..4294967295; `free_heap` integer 0..4294967295. None of them individually required.
- `uptime_sec` (heartbeat): integer 0..4294967295.
- `state`: enum `online|offline`. `reason`: string maxLength 128.
- `hardware`: string 1..64. `firmware_version`: string 1..32.
- `capabilities`: array, uniqueItems, maxItems 16, items enum `telemetry|video_stream|snapshot|audio_stream|recording|motion_detection|object_detection|actuator|ptz|printer_monitoring|remote_config|ota`.
- `sample_interval_sec`: integer 1..86400.
- `sensors`: array 1..16, item `additionalProperties:false`, required `id` (`^[a-z0-9_]{1,32}$`), `driver` (`^[a-z0-9_]{1,32}$`), `metrics` (array 1..32 of `^[a-z0-9_]{1,32}$`, uniqueItems).

Payload size limits are enforced outside the schema (backend 8 KiB, broker 16 KiB).

Executor discretion (not contract): file-internal layout, ADR wording, schema `$id` values, descriptions, test helper names, number of extra valid/invalid fixtures beyond one per rule.
