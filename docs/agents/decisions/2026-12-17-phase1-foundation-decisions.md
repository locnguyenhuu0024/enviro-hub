# Decisions: Phase 1 Foundation

Status: ACTIVE
Specification: `docs/agents/specs/2026-12-17-phase1-foundation-design.md`
Plan: `docs/agents/plans/2026-12-17-phase1-foundation.md`

Owning checkout: `D:/working/Ca Nhan/enviro-hub`, branch `feature/phase1-foundation`, base revision `675142c`.

## User Decisions

### D-001 — Scope
Decision: Execute roadmap Phase 1 Foundation only: ADRs, MQTT JSON Schema v1, OpenAPI, Go backend (ingest, registry, dedup, latest, history, liveness), PostgreSQL migrations, node simulator, Docker Compose stack. Flutter, firmware, alert rules, camera and printer are out of scope.
Impacts: all REQ, P01–P05, T01–T05.

### D-002 — Agents may create new non-secret configuration files
Decision: The user explicitly authorizes implementation executors to **create new** configuration files listed in the plan (for example `go.mod`, `go.work`, `docker-compose.yml`, `mosquitto.conf`, `acl`, `Dockerfile`, `.env.example`, `.gitignore`, `.gitattributes`). This is a task-scoped exception to the protected-configuration write rule.
Limits: files must not contain secrets (placeholders only); agents must not read or modify any configuration file that existed before the creating task, nor any `.env`/secret file; `go.sum` is created/updated only by `go mod tidy`/`go get` run by the executor that created the corresponding `go.mod`. Each task lists its exact config files in its Allowed Write Surface.
Impacts: T01–T05.

### D-003 — Toolchain
Decision: The user installs Go and Docker (Docker Desktop on Windows) before execution. Implementation stays in Go.
Impacts: Definition of Ready for T01–T05; verification is `BLOCKED_ENVIRONMENT` until installed.

### D-004 — Owning branch
Decision: Create branch `feature/phase1-foundation` in the current checkout (done). No commit/push authorized.

### D-005 — Ordering across reboots
Decision: Add a persisted monotonic `boot_counter` (uint32 stored in node flash, incremented on each boot). Ordering for `latest` is `(boot_counter, sequence)` lexicographic; clock time is not used for ordering.
Impacts: REQ-002, REQ-004, INV-002, EDGE-003/004/016.

### D-006 — Invalid metric in message
Decision: Reject the whole telemetry message if any part is invalid; count and log the reason.
Impacts: REQ-003, EDGE-006/007/015.

### D-007 — Registration
Decision: Nodes are pre-provisioned via backend CLI (with MQTT credential). Sensors of a known, enabled node are auto-created from metadata or first telemetry.
Impacts: REQ-005, EDGE-010.

### D-008 — REST API authentication
Decision: Static bearer token supplied by the operator via environment (`API_TOKEN`). JWT/user model deferred to Phase 2.
Impacts: REQ-007.

### D-009 — MQTT TLS deferred
Decision: No TLS in Phase 1; LAN + Tailscale only. Plaintext LAN credential exposure is an accepted risk (RISK-003). A commented-out `listener 8883` block is prepared.
Impacts: REQ-009.

### D-010 — Technology stack
Decision: `github.com/eclipse/paho.mqtt.golang` (MQTT 3.1.1), `github.com/jackc/pgx/v5` + pgxpool, `github.com/pressly/goose/v3` (embedded SQL migrations), stdlib `net/http` (Go 1.22+ routing), `github.com/santhosh-tekuri/jsonschema/v6`, `github.com/testcontainers/testcontainers-go`, `log/slog`, PostgreSQL 17 (`postgres:17-alpine`), `eclipse-mosquitto:2.0` with `password_file` + ACL.
Impacts: T01–T05.

### D-011 — Liveness thresholds
Decision: `stale` after 3 × `sample_interval_sec` without telemetry/heartbeat; `offline` after 10 × interval or immediately on a retained/LWT `status=offline`.
Impacts: REQ-006.

### D-012 — Retention
Decision: Keep raw measurements indefinitely in Phase 1; prune `telemetry_ingest_keys` older than 7 days.
Impacts: REQ-002, P02.

### D-013 — Executor transport: direct `codex exec`
Source: CCB `dispatch.py` path allowlist rejects `.json/.yaml/.sh/.conf`, `go.mod`, `go.sum`, `Dockerfile` and `infrastructure/**` (BLOCKED_ROUTE for every task as planned).
Decision: Dispatch each task by invoking `codex exec` directly with explicit `--model <Target Model>` and `-c model_reasoning_effort=<Target Effort>`, `--sandbox workspace-write` with network access (Go module download), `--output-schema schemas/ccb_executor_report.schema.json`. The coordinator performs the pre/post `git status` scope check against the task's Allowed Scope manually, then audits independently. Effective route recorded as `UNVERIFIABLE`.
Impacts: T01–T05 dispatch only; contracts unchanged.

## Coordinator technical choices (non-product; listed for transparency, approved with the plan)

- C-001: Unit codes are ASCII UCUM-like: `Cel`, `%RH`, `hPa`, `ppm`, `ug/m3`, `lx`, `UVI`, `dB`, `dBm`, `s`, `By`, `V`, `A`, `W`, `mm`, `%`, `1`, `bool`. No unit conversion in v1; non-canonical unit is invalid.
- C-002: Measurements with `time_quality=unsynced` are stored with `measured_at = NULL`; history positions them at `received_at` (`effective_at`).
- C-003: Backend payload cap 8 KiB (checked before JSON parse); broker `max_packet_size 16384`.
- C-004: Go module layout with `go.work`: `protocol/` (schemas + embed), `backend/`, `tools/node-simulator/`. Simulator never imports `backend/internal`.
- C-005: Migrations run by a one-shot `server migrate up` (Compose `migrate` service); the server never migrates implicitly.
- C-007: REST wire format (response envelopes, `next_cursor`, RFC 9457 problem, health payloads) as fixed in spec REQ-007; locations not exposed in Phase 1. Added after T01 attempt 1 returned BLOCKED on this gap (contract completion, no product-semantic change).
- C-008: Exhaustive protocol field/QoS contract in spec Appendix A (heartbeat QoS 0; status/metadata/LWT QoS 1 retained; health field types). Added after T01 attempt 3 BLOCKED on this gap.
- C-009: `measurements` stores `boot_id`; uniqueness is `(sensor_id, metric_type_id, boot_id, boot_counter, sequence)` so history survives boot_counter regression/reset (T02 attempt 1 finding). `latest_measurements` also stores boot_id; ordering stays `(boot_counter, sequence)`.
- C-010: Integration tests accept `TEST_DATABASE_URL` (admin URL to a disposable PostgreSQL 17); each test creates and drops its own database. When unset they fall back to testcontainers-go. Reason: the Codex sandbox cannot reach the Docker engine; the coordinator runs a localhost-only disposable container.
- C-011: Backend runtime image `alpine:3` + non-root user instead of distroless, so the Compose healthcheck can use busybox wget without adding a healthcheck subcommand. T05 Docker verification is run by the coordinator outside the Codex sandbox.
- C-006: `boot_counter` regression (e.g. flash wiped) is detected and logged; history is stored but `latest` is not updated until an operator runs `server node reset-epoch <id>`.

## Change Log

| Revision | Change | Reason |
|---|---|---|
| 1 | Initial | Planning cycle 1 |
