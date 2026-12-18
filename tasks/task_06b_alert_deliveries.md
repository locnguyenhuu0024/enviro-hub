# Task 06b — Delivery statuses on the alert detail endpoint

Status: PASS
Agent Role: implementation_executor
Executor Class: E2
Target Model: gpt-6.2-sol
Target Effort: low
Target Route: gpt-6.2-sol / low
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md` (r4)
Plan Steps: P06 (r4 addition)
Requirements: REQ-009, REQ-015 (data for alert detail), decision D-022
Acceptance Criteria: AC-010 (extended by D-022), AC-016 (data part)

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=low`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: low
Observed Effective Model: UNVERIFIABLE
Observed Effective Effort: UNVERIFIABLE

## 2. Objective

Implement D-022: `GET /api/v1/alerts/{id}` returns `AlertEventDetail` (the `AlertEvent` fields plus `deliveries`). Document it in `protocol/openapi.yaml`.

Done when: RED then GREEN proven; build gate PASS; unit suite green (integration and race are run by the coordinator).

## 3. Preconditions

Predecessors: T06 = PASS, T07 = PASS
Required decisions: D-001..D-022, C-001..C-012 (decision ledger).
Environment: Go >= 1.23 on PATH. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `backend/internal/store/alerts*.go` (query for an event's deliveries; tests)
- `backend/internal/httpapi/alerts*.go` and new `backend/internal/httpapi/task06b_*_test.go`; `backend/internal/httpapi/openapi_test.go` only to cover the new response
- `protocol/openapi.yaml` (new `AlertEventDetail` and `NotificationDelivery` schemas; the `GET /api/v1/alerts/{id}` 200 response)
- `backend/internal/httpapi/task06_integration_test.go` — only the assertion in `TestTask06RulesAlertsAndTelegram` that compares the raw ack and detail bodies (CL-T06b-1)

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`, `backend/go.mod`, `backend/go.sum`, `backend/migrations/**`;
- change the list endpoint, the ack endpoint, the realtime payloads, or any other contract beyond D-022;
- add dependencies;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. Store: a read of all `notification_deliveries` rows for one `alert_event_id`, ordered by `created_at, id`, returning `channel, kind, status, attempts, last_error, created_at, next_attempt_at, sent_at` (UTC). No other columns.
2. `GET /api/v1/alerts/{id}`: response 200 body = every existing `AlertEvent` field unchanged plus `"deliveries": [...]` (always present; `[]` when none). Read the event and its deliveries consistently (same transaction or snapshot). 400/404/401/500 behaviour unchanged.
3. JSON for each delivery: `{"channel":"telegram","kind":"fired|resolved|data_stale","status":"pending|sending|sent|failed|suppressed","attempts":0,"last_error":null|"<code>","created_at":"...Z","next_attempt_at":"...Z"|null,"sent_at":"...Z"|null}`. Timestamps RFC 3339 UTC with `Z`, same formatting as existing alert timestamps.
4. `protocol/openapi.yaml`: add `NotificationDelivery` (all fields required, nullable where stated) and `AlertEventDetail` (`allOf` `AlertEvent` + required `deliveries` array); point only the `GET /api/v1/alerts/{id}` 200 response to `AlertEventDetail`. The existing OpenAPI response validation tests must cover the new response.
5. Secret hygiene: deliveries never include a token, chat id, URL or message text (INV-005).

Invariants: INV-005, INV-006. Do not invent missing product semantics; return BLOCKED with evidence.

## 7. External Configuration / Environment Actions

None.

## 8. Tests

See below.

## 9. Mandatory Verification

### RED
Scenario/method: Tests first, observed failing: the detail response lacks `deliveries`; for an event with a suppressed `fired` and a sent `resolved` delivery, the detail lists both in creation order with codes and nullable timestamps; an event with no deliveries returns `"deliveries": []`; the list and ack responses do not contain `deliveries`; the detail response validates against the OpenAPI `AlertEventDetail` schema.
Actual: Attempt 2: before implementation `TestOpenAPIResponses/AlertDetail` exited 1 (response lacked `deliveries` and referenced `AlertEvent` instead of `AlertEventDetail`).
Status: PASS

### GREEN
Scenario/method: The same tests pass; `go test -count=1 ./...` green. Coordinator: integration suite (`-tags integration`), `go test -race` for `httpapi` and `store` in the `golang:1.27` container, `cd protocol && go test ./...`.
Actual: Executor: OpenAPI response test and `go test -count=1 ./...` pass; integration tests compile. Coordinator: `go build ./... && go vet ./...` ok; `go test -count=1 ./...` ok; `go test -count=1 -tags integration ./...` all packages ok (incl. new `task06b_deliveries_integration_test.go` and the adjusted T06 assertion); `cd protocol && go test ./...` ok; `go test -race -count=1 ./...` in `golang:1.27` ok.
Status: PASS

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd backend && go build ./... && go vet ./...`
Result: PASS (coordinator rerun, exit 0)

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Base HEAD `d07ce8b`. Attempts: 2. a1 BLOCKED (scope: an existing T06 integration assertion compared raw ack and detail bodies) → CL-T06b-1. a2 COMPLETED.
Scope: PASS — `backend/internal/store/alerts.go`, `alerts_deliveries.go`, `backend/internal/httpapi/alerts.go`, `openapi_test.go`, the single CL-T06b-1 assertion in `task06_integration_test.go`, new `task06b_deliveries_integration_test.go`, `protocol/openapi.yaml`. No migration, dependency or protected-file change.
Acceptance: D-022 PASS — detail returns `AlertEventDetail` (AlertEvent fields + always-present `deliveries` ordered by created_at, id; codes only, UTC timestamps, nullable fields null) read in one repeatable-read read-only transaction; list, ack and realtime payloads unchanged; OpenAPI `NotificationDelivery`/`AlertEventDetail` added and validated.
Note: the handler reaches `AlertDetail` through a type assertion on the store (`router.go`'s `apiStore` interface was out of scope); a store without it returns 500. Acceptable for the single production store; fold into `apiStore` in a later cleanup.
Task buildability gate: PASS. Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/low, D-019). Parent route inheritance: NO. Route assessment: FIT.
Verdict: PASS

## 12. Coordinator Clarifications (2026-12-18)

- CL-T06b-1 (answers attempt-1 BLOCKED, scope): `TestTask06RulesAlertsAndTelegram` in `backend/internal/httpapi/task06_integration_test.go` asserts the raw acknowledgement and detail bodies are byte-equal for a resolved event, which D-022 makes false by design. Change only that assertion so it compares the shared `AlertEvent` fields (decode both; detail minus `deliveries` equals the ack body) and still proves that acknowledging a resolved event leaves it unchanged. No other change to that file.
