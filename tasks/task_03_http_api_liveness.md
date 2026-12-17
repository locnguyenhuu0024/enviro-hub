# Task 03 — HTTP API and liveness

Status: PASS
Agent Role: implementation_executor
Executor Class: E3
Target Model: gpt-6.2-sol
Target Effort: medium
Target Route: gpt-6.2-sol / medium
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase1-foundation-design.md`
Plan: `docs/agents/plans/2026-12-17-phase1-foundation.md`
Plan Steps: P03
Requirements: REQ-006, REQ-007
Acceptance Criteria: AC-006, AC-007

## 1. Dispatch Compliance

Dispatch per decision D-013: direct `codex exec` with explicit `--model` and `model_reasoning_effort` (CCB dispatch.py is not used because its path allowlist rejects required files). The coordinator performs the pre/post git status scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: unavailable
Observed Effective Effort: unavailable

## 2. Objective

Implement pure liveness function and the REST API exactly per protocol/openapi.yaml with bearer auth, problem+json, keyset pagination, healthz/readyz; wire into `serve`.

Done when: RED-005/006/007 and GREEN-003/004 proven by tests; build gate PASS.

## 3. Preconditions

Predecessors: T02 = PASS
Required decisions: see decision ledger (D-001..D-012, C-001..C-006).
Environment: Go >= 1.23 on PATH; Docker running. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `backend/internal/liveness/** (new)`
- `backend/internal/httpapi/** (new)`
- `backend/internal/store/** (additive read queries only; do not change ingest semantics)`
- `backend/cmd/server/** (wiring)`
- backend/go.mod, backend/go.sum (only if needed)

New configuration files in this list are authorized under D-002 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file, `.env`, or files under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope or change contracts defined in the spec/OpenAPI/schemas;
- add dependencies other than those in D-010 (plus those explicitly named in this task);
- commit, stage, push or alter Git state.

## 6. Executor Contract

1. liveness.Status(lastSeen *time.Time, interval time.Duration, lastStatus string, lastStatusAt *time.Time, now time.Time) (State, staleAfter, offlineAfter) per REQ-006 / D-011.
2. Router stdlib ServeMux with method patterns; middleware: bearer token via crypto/subtle.ConstantTimeCompare on /api/v1/*; empty API_TOKEN at startup => refuse to start.
3. Handlers per REQ-007; validation of limit/from/to/cursor; cursor = base64url(JSON{effective_at,id}); responses match openapi.yaml schemas (add a test that loads openapi.yaml and checks response field names for each endpoint, or kin-openapi response validation if dependency-free alternative impossible — do NOT add dependencies other than github.com/getkin/kin-openapi, which is allowed for tests).
4. /readyz: DB ping + MQTT IsConnectionOpen; 503 otherwise.

Invariants: INV-001..INV-008 as applicable. Do not invent missing semantics; return BLOCKED with evidence.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned: install Go/Docker; create `.env` from `.env.example` (spec §17).
Discovered additional action during execution: report in the same schema.

## 8. Tests

- See plan §7 (P03).

## 9. Mandatory Verification

### RED
Scenario/method: Tests first: no token / wrong token -> 401 (RED-005); from without Z, range >31d, limit 0/5001, bad cursor -> 400 (RED-006); liveness table at 2.9x/3x/9.9x/10x interval, never-seen, post-LWT (RED-007). Observe failures.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: Seed DB via store in integration test; GET latest/history return expected values/ordering/pagination (GREEN-003); fresh data online (GREEN-004). `cd backend && go test ./... && go test -tags integration ./...`.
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

Attempts: 1 (COMPLETED).
Scope: PASS — liveness/**, httpapi/**, store/api_reads.go (additive), config/http.go, cmd/server/main.go + main_test.go, go.mod/go.sum. Coordinator added `backend/internal/config/**` to the dispatch scope (API_TOKEN/HTTP_ADDR) — recorded here. Stray generated go.work.sum removed by coordinator.
Acceptance: AC-006, AC-007 PASS — liveness boundary table; 401 with WWW-Authenticate; 400 parameter cases; responses validated against protocol/openapi.yaml with kin-openapi; integration test covers latest, history ordering/pagination, device filter.
Code review: Status() matches REQ-006/D-011; bearer middleware on /api/v1/ with constant-time compare of hashes; health endpoints unauthenticated; empty API_TOKEN refuses start.
RED evidence: executor observed 404s / liveness failures before implementation (exit 1).
GREEN evidence: coordinator rerun unit + integration suites -> ok.
Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/medium, D-013). Parent route inheritance: NO.
Task buildability gate: PASS — coordinator rerun `cd backend && go build ./... && go vet ./...` exit 0.
Verdict: PASS

## 12. Coordinator Clarifications (pre-dispatch; precedence: decision ledger > spec (REQ-006/007, C-007) > this section > task body > plan)

- Additional allowed write path: `backend/internal/platform/mqtt/**` (additive only: expose a connection-state method such as `IsConnected() bool` for `/readyz`; do not change ingest/ack behaviour).
- Liveness inputs come from `nodes`: `last_seen_at`, `sample_interval_sec`, `last_status`, `last_status_at`. `offline` when never seen, or `last_status='offline'` and `last_status_at >= last_seen_at`, or `now - last_seen_at >= 10*interval`; `stale` when `>= 3*interval`; else `online`. `stale_after_sec = 3*interval`, `offline_after_sec = 10*interval`.
- `GET /devices`: ordered by node_id ascending; cursor = base64url(JSON `{"node_id": "..."}`) meaning "after this node_id"; `status` filter (`online|stale|offline`, other values -> 400) is applied after computing liveness in Go; Phase 1 may load all nodes and paginate in memory (node counts are small).
- `GET /devices/{id}/history`: `metric` required and must be a registry key (unknown -> 400); `sensor_id` optional (unknown sensor -> 200 with empty items); defaults: both absent -> [now-24h, now); only `from` -> to=now; only `to` -> from=to-24h; `from >= to` -> 400; range > 31 days -> 400. Cursor = base64url(JSON `{"effective_at": RFC3339Nano, "id": int}`) meaning strictly after `(effective_at, id)`; malformed cursor -> 400. `from`/`to` in the response echo the resolved range.
- `value` in responses uses the stored typed column (number/boolean/string) or null.
- `serve` runs ingest and HTTP together; `API_TOKEN` required (empty -> exit 1 with error, before listening); `HTTP_ADDR` default `:8080`; graceful shutdown on SIGINT/SIGTERM (http.Server.Shutdown with 10 s timeout).
- 401 response body is problem+json with title `Unauthorized`; also send `WWW-Authenticate: Bearer`.
- 404 for unknown device on all `/devices/{id}*` endpoints; unknown routes -> 404 problem+json.
- OpenAPI conformance: a test loads `protocol/openapi.yaml` and validates actual handler responses (github.com/getkin/kin-openapi allowed as test dependency) for each endpoint's 200 and one error case.
- Integration tests: same harness as T02 (`TEST_DATABASE_URL` set in your environment; do not print it; create/drop a database per test; testcontainers fallback). Do not try to reach Docker.
- Executor discretion for implementation-internal gaps: choose the simplest option and record it in a report check instead of BLOCKED.
