# Task 06 — Backend alert data, REST reads and OpenAPI

Status: READY
Agent Role: implementation_executor
Executor Class: E3
Target Model: gpt-6.2-sol
Target Effort: medium
Target Route: gpt-6.2-sol / medium
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md`
Plan Steps: P06
Requirements: REQ-005, REQ-006, REQ-009
Acceptance Criteria: AC-005, AC-006, AC-010

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=medium`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: PENDING
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: PENDING
Observed Effective Effort: PENDING

## 2. Objective

Add the store and ingest hook, the alert data model and seed, the rules CRUD, alerts read/ack, `/metrics`, `/system`, `/series`, Telegram config parsing and the test-delivery endpoint, all documented in OpenAPI. The rule engine and the Telegram sender are NOT part of this task (T07).

Done when: RED-003 then GREEN-003 proven, plus the AC-005/006/010 tests; build gate PASS; all Phase 1 tests still pass.

## 3. Preconditions

Predecessors: none
Required decisions: D-001..D-020, C-001..C-011 (decision ledger).
Environment: Go >= 1.23 on PATH; Docker running (integration tests via the Phase 1 harness, `-tags integration`). Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `backend/internal/store/**` (additive; ingest semantics unchanged apart from `LatestAdvanced`)
- `backend/internal/ingest/**` (optional `OnCommitted` hook only)
- `backend/internal/httpapi/**`
- `backend/internal/config/**`
- `backend/cmd/server/**` (wiring)
- `backend/migrations/00003_alerts.sql`, `backend/migrations/00004_seed_default_rule.sql` (new)
- `protocol/openapi.yaml` (additive)
- `docs/adr/0009-alert-rules-engine.md` (new; data and API part)

New configuration files in this list are authorized under D-020 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger;
- add dependencies other than those named in spec §9 and this task;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. `store.IngestResult` gains `LatestAdvanced []SeriesKey{SensorID int64; SensorKey string; Metric string}`, filled from the latest upsert's RowsAffected. It is empty for duplicate or older data (REQ-005).
2. `ingest.Handler` gets an optional `OnCommitted func(nodeID string, r store.IngestResult)`, invoked only after a successful commit. Wire it as a no-op for now.
3. Migrations exactly per spec §6 (tables, CHECKs, partial unique index, FKs) and the D-008 seed (`seed_key='drybox-001-dht11-humidity'`, node `drybox-001`, sensor `dht11`, humidity, gt 30 / 3600 s, recovery lt 28 / 600 s, cooldown 600, notify_telegram true). The down migrations reverse them.
4. REST per spec REQ-006 and REQ-009, with problem+json, 400 `errors:[{field,message}]`, 409/413/415. Rules: GET list (`?node_id=`), POST (201 + Location), GET/PUT (version required)/DELETE (204). A DELETE or disable of a rule with an open firing event marks that event resolved with `rule_deleted` / `rule_disabled` in the same transaction. Alerts: list (filters, keyset cursor by `triggered_at desc, id desc`), get, ack (idempotent). `/metrics`, `/system` (`version` from `APP_VERSION`, default `dev`; `telegram_configured`; `realtime_path`), `/series` per REQ-009.
5. Telegram config in `config`: both `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` set → configured; exactly one → `serve` exits 1 with an error naming the missing variable (never a value); neither → disabled. `POST /api/v1/notifications/telegram/test` inserts a `notification_deliveries` row with kind `test`, status `pending` (configured) and returns 202, or returns 409 when not configured.
6. OpenAPI: add all paths and schemas (spec §9). Extend the existing OpenAPI response validation test to every new endpoint (200 plus at least one error each).
7. ADR-0009 records the data model, the validation rules and the hysteresis constraint.

Invariants: INV-001..INV-007 as applicable. Do not invent missing product semantics; return BLOCKED with evidence. For implementation-internal gaps, choose the simplest option and record it in the report.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned actions UO-01..UO-05 are in spec §17. Report any newly discovered action in the same format.

## 8. Tests

See the RED/GREEN sections below and plan §7.

## 9. Mandatory Verification

### RED
Scenario/method: Write the tests first and observe them fail: gt rule with recovery threshold 31 > 30 → expect 400 `errors[].field=recovery.threshold`; PUT with a stale version → expect 409; unknown field → 400; series with 7 d and bucket 60 → 400; Telegram half-configured → `serve` error. Integration: `LatestAdvanced` empty for a duplicate message and for an older `(boot_counter, sequence)`.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: `cd backend && go test ./... && go test -tags integration ./...`: POST valid rule → 201, matches OpenAPI; GET shows it; seeded rule present after `migrate up` and absent after down; series buckets min/max/avg/count/error_count correct on seeded data (sensor_error counted only in error_count); metrics/system/alerts responses validate; Phase 1 tests unchanged and green.
Actual: PENDING
Status: PENDING

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd backend && go build ./... && go vet ./...`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

PENDING
