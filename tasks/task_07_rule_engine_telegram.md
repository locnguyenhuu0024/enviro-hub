# Task 07 — Rule engine and Telegram notifier

Status: READY
Agent Role: implementation_executor
Executor Class: E4
Target Model: gpt-6.2-sol
Target Effort: high
Target Route: gpt-6.2-sol / high
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md`
Plan Steps: P07
Requirements: REQ-007, REQ-008
Acceptance Criteria: AC-007, AC-008

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=high`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: PENDING
Requested Model: gpt-6.2-sol
Requested Effort: high
Observed Effective Model: PENDING
Observed Effective Effort: PENDING

## 2. Objective

Implement the alert state machine (spec §8.2) fed by the ingest hook and a 15 s ticker, and the Telegram outbox worker with retry and secret hygiene.

Done when: RED-004/RED-005 then GREEN-004/GREEN-005 proven; `go test -race` clean for the new packages; build gate PASS.

## 3. Preconditions

Predecessors: T06 = PASS
Required decisions: D-001..D-020, C-001..C-011 (decision ledger).
Environment: Go >= 1.23 on PATH; Docker running (integration tests via the Phase 1 harness, `-tags integration`). Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `backend/internal/alerting/**` (new)
- `backend/internal/notify/**` (new; `notify/telegram`)
- `backend/internal/store/alerts*.go` (alert persistence queries)
- `backend/internal/httpapi/**` (only to call engine re-evaluation/resolution on rule changes)
- `backend/cmd/server/**` (wiring)
- `docs/adr/0009-alert-rules-engine.md` (complete the engine part)

New configuration files in this list are authorized under D-020 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger;
- add dependencies other than those named in spec §9 and this task;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. `alerting.Engine`: per (rule, sensor) evaluation recomputed from `measurements` over `[now − max(duration, recovery_duration) − 3×interval, now]` ordered by `(effective_at, boot_counter, sequence)`. Implement the spec §8.2 table exactly, including C-001 quality, C-003 freshness and run breaking, cooldown suppression, duration 0, and restart recovery (load `alert_states` + open events, recompute; never duplicate an open event).
2. Inject a clock interface. The core evaluator is a pure function over (rule, samples, previous state, now), so it can be table-tested.
3. Feed: the T06 `OnCommitted` hook does a non-blocking coalescing send into a buffered channel (capacity 64, drop when full); plus a 15 s ticker. Each transition commits state + event + outbox rows in one transaction. Expose a post-commit callback `OnTransition(evt)` (used by T08 for broadcasts; a no-op here).
4. Rule changes from REST (T06 handlers): a threshold-only edit keeps the open event; a node/sensor/metric change resolves it with `rule_changed`. A node disabled through the CLI resolves with `node_disabled` on the next evaluation.
5. `notify/telegram.Worker`: claims rows with `FOR UPDATE SKIP LOCKED` every 5 s and on `Wake()`. Sends `POST {base}/bot{token}/sendMessage` `{chat_id,text,disable_web_page_preview:true}` with a 10 s timeout. Retry per REQ-008 (429 `retry_after`; 5xx/network schedule up to 10 attempts or 24 h; 400/401/403 permanent). When disabled, rows become `suppressed`/`not_configured`. Message texts exactly as REQ-008, time in `Asia/Ho_Chi_Minh` (import `time/tzdata`).
6. Secret hygiene: map every transport error to a code before logging or storing it. Never log a URL, the token or the chat id.
7. Wire engine and worker into `serve` with graceful shutdown.

Invariants: INV-001..INV-007 as applicable. Do not invent missing product semantics; return BLOCKED with evidence. For implementation-internal gaps, choose the simplest option and record it in the report.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned actions UO-01..UO-05 are in spec §17. Report any newly discovered action in the same format.

## 8. Tests

See the RED/GREEN sections below and plan §7.

## 9. Mandatory Verification

### RED
Scenario/method: Table tests with a fake clock, written first and observed failing: 59 min above 30 → no fire; a 240 s gap inside the window → no fire; firing then stale → stays firing, exactly one data_stale delivery; 29 during recovering → no resolve; sensor_error samples during recovery → no resolve; a second fire inside cooldown → delivery suppressed. Telegram fake (`httptest.Server`): a network error → captured logs and DB rows do not contain the token; 429 with retry_after 7 → no attempt before 7 s.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: 60 min > 30 fires exactly once; restart the engine (new instance, same DB) → still one open event (integration); 10 min < 28 → resolved `recovered`; the fake Telegram receives exactly one fired and one resolved message with the REQ-008 Vietnamese text and +07:00 time; a late synced fill of a gap enables firing on the next evaluation. `go test -race ./internal/alerting/... ./internal/notify/...` plus the full backend unit and integration suites.
Actual: PENDING
Status: PENDING

Verification ceiling: V3

### Task Buildability Gate

Required: YES
Exact build command: `cd backend && go build ./... && go vet ./...`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

PENDING
