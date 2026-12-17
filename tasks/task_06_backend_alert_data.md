# Task 06 — Backend alert data, REST reads and OpenAPI

Status: PASS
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

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: unavailable
Observed Effective Effort: unavailable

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
Actual: Before implementation the RED tests failed (exit 1: missing routes, Telegram validation, 404 on rule create, LatestAdvanced absent); after implementation the RED suite passes.
Status: PASS

### GREEN
Scenario/method: `cd backend && go test ./... && go test -tags integration ./...`: POST valid rule → 201, matches OpenAPI; GET shows it; seeded rule present after `migrate up` and absent after down; series buckets min/max/avg/count/error_count correct on seeded data (sensor_error counted only in error_count); metrics/system/alerts responses validate; Phase 1 tests unchanged and green.
Actual: go test ./... and go test -tags integration ./... ok (coordinator rerun).
Status: PASS

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd backend && go build ./... && go vet ./...`
Result: PASS — cd backend && go build ./... && go vet ./... exit 0 (coordinator rerun)

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Attempts: 4 (a1–a3 BLOCKED on contract clarifications, a4 COMPLETED)
Scope: PASS — only Allowed Scope paths changed (store, ingest hook, httpapi, config/telegram.go, cmd/server, migrations 00003/00004, protocol/openapi.yaml, ADR-0009). No protected file touched. Stray `go.work.sum` removed by executor and coordinator.
Acceptance: AC-005 PASS (LatestAdvanced set only when latest upsert advances; cleared on error; hook invoked after commit). AC-006 PASS (migrations match spec §6 incl. hysteresis CHECK, partial unique firing index, test-row CHECK; seed per D-008; CRUD validation, 409 version, 413/415, unknown fields; delete/disable resolve open event). AC-010 PASS (series date_bin per sensor with sensor_error only in error_count; metrics/system/alerts/ack; OpenAPI validation of each operation's success status + an error).
Code review: additive; Phase 1 behaviour preserved; OnCommitted is a no-op until T07/T08.
RED evidence: executor observed failures before implementation (missing routes, Telegram startup validation, stale version, LatestAdvanced absent).
GREEN evidence: coordinator rerun `cd backend && go build ./... && go vet ./... && go test -count=1 ./... && go test -count=1 -tags integration ./...` and `cd protocol && go test ./...` → all ok.
Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/medium, D-019). Parent route inheritance: NO. Attempts 1–3 returned BLOCKED on contract gaps (answered by CL-T06-1..5); attempt 4 COMPLETED.
Task buildability gate: PASS — coordinator rerun `cd backend && go build ./... && go vet ./...` exit 0.
Route assessment: FIT (blocked attempts were contract gaps, not capability).
Verdict: PASS

## 12. Coordinator Clarifications (attempt 2; precedence: decision ledger > spec > this section > task body)

- CL-T06-1 (answers attempt-1 BLOCKED): "200 plus at least one error each" means each operation's **specified success status** — 200 for reads/ack/PUT, 201 for POST `/alert-rules`, 204 for DELETE `/alert-rules/{rule_id}`, 202 for POST `/notifications/telegram/test` — plus at least one error response per operation, all validated against `protocol/openapi.yaml`.
- CL-T06-2 (answers attempt-2 BLOCKED): `/series` **requires** `sensor_id`; missing or empty `sensor_id` → 400 (`errors[].field = sensor_id`). Unknown sensor of a known device → 200 with empty `items` (same as `/history`). The response echoes `sensor_id`. No cross-sensor aggregation.
- CL-T06-3 (pre-emptive, to avoid further stops):
  - `/alerts` `from`/`to` filter on `triggered_at` (`from` inclusive, `to` exclusive); both optional; RFC 3339 with `Z`, same parsing as `/history`.
  - POST/PUT rule with a `node_id` that matches the regex but is not provisioned → 400 `errors[].field = node_id`. The migration seed is exempt (no FK).
  - PUT body is the full `AlertRuleInput` plus `version` (integer, required); the response is the updated `AlertRule` with `version + 1`.
  - `Location` header for 201 is `/api/v1/alert-rules/{id}`.
  - Ack on an already-acknowledged or resolved event → 200 with the event unchanged (idempotent); unknown id → 404.
  - `/series` with a non-numeric metric (e.g. `motion`) → 400 `errors[].field = metric`.
  - `rule_id` path parameter must be a positive integer, otherwise 400.
  - `alert_states` rows are created by the engine (T07); `AlertRule.states` is an empty array until then.
- CL-T06-4 (answers attempt-3 BLOCKED): `/series` uses exactly the `/history` time-range defaults and validation (both absent → [now−24h, now); only `from` → `to`=now; only `to` → `from`=`to`−24h; `from >= to` → 400; range > 31 days → 400), and the response echoes the resolved `from`/`to`.
- CL-T06-5 (standing delegation for this task): for any remaining parameter default, parsing, ordering, error-mapping or response-field detail not stated in the spec or these clarifications, **mirror the existing Phase 1 endpoint conventions** (`/history`, `/devices`) and record the choice under `checks`. Do not return BLOCKED for such details; BLOCKED is reserved for contradictions with the spec, scope overruns and missing tools.
