# Task 08b — Application-level ping/pong on the realtime stream

Status: PASS
Agent Role: implementation_executor
Executor Class: E2
Target Model: gpt-6.2-sol
Target Effort: low
Target Route: gpt-6.2-sol / low
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md` (r3)
Plan Steps: P08 (r3 addition)
Requirements: REQ-011, REQ-014 (silence detection), decision D-021
Acceptance Criteria: AC-012 (extended by D-021)

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=low`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: low
Observed Effective Model: UNVERIFIABLE
Observed Effective Effort: UNVERIFIABLE

## 2. Objective

Implement D-021 in the realtime hub: an authenticated client's `{"type":"ping"}` text frame is answered, to that client only, with a `pong` envelope carrying the current sequence without incrementing it. Document it in `protocol/realtime.md` and ADR-0010.

Done when: RED then GREEN proven; build gate PASS; unit suite green (integration and race are run by the coordinator).

## 3. Preconditions

Predecessors: T08 = PASS
Required decisions: D-001..D-021, C-001..C-012 (decision ledger).
Environment: Go >= 1.23 on PATH. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `backend/internal/realtime/**`
- `backend/internal/httpapi/task08_stream_test.go` (extend) or a new `backend/internal/httpapi/task08b_*_test.go`
- `protocol/realtime.md`
- `docs/adr/0010-realtime.md`

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`, `backend/go.mod`, `backend/go.sum`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger beyond D-021;
- add dependencies;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. After successful authentication (header or first-message auth), the hub reads inbound text frames. A frame that parses as JSON with `"type":"ping"` produces, for that client only, the envelope `{"v":1,"type":"pong","epoch":<process epoch>,"seq":<current seq>,"ts":"<UTC now, Z>","data":{}}`.
2. `seq` in the pong is the last allocated broadcast sequence (the same rule `hello` uses). A pong never increments the sequence: the next broadcast after any number of pongs has `seq = previous + 1`.
3. Ordering: the pong is enqueued into the client's existing ordered outbound queue while holding the hub lock used by `Broadcast`, so every broadcast with seq ≤ pong.seq destined for that client is delivered before the pong. The socket is still written only by the client's writer goroutine. A full queue follows the existing overflow path (`resync_required`, close 4008). Publishers never block.
4. Any inbound application frame from an authenticated client extends the read deadline to 60 s. Malformed JSON and other `type` values are ignored (no reply, no close). The 4 KiB inbound limit, auth flow, close codes, control ping/pong keepalive and the 32-client limit are unchanged.
5. A `{"type":"ping"}` sent before authentication is not an auth frame: first-message auth still fails with 4401 and counts toward the limiter, as today.
6. `protocol/realtime.md`: document the `pong` server message, the `ping` client message, that clients should send `ping` every `heartbeat_sec`, that any server message resets the client silence timer (reconnect after > 2 × `heartbeat_sec` of silence), and that `pong.seq` greater than the last seen seq means a gap → one debounced snapshot reload. ADR-0010: one short paragraph recording D-021 and why (browsers cannot observe control frames).

Invariants: INV-004 (publishers never block on clients), INV-005, INV-006. Do not invent missing product semantics; return BLOCKED with evidence.

## 7. External Configuration / Environment Actions

None.

## 8. Tests

See below.

## 9. Mandatory Verification

### RED
Scenario/method: Tests first, observed failing: after `hello`, sending `{"type":"ping"}` yields a `pong` with `seq == hello.seq` and the same epoch; after one broadcast, a ping yields the measurement first and then a pong with `seq == hello.seq + 1`; two pings followed by a broadcast give the broadcast `seq == hello.seq + 1` (pongs do not increment); a malformed frame and `{"type":"other"}` get no reply and do not close the socket; a `{"type":"ping"}` first frame without auth closes with 4401.
Actual: Executor: the authenticated client timed out waiting for a pong at seq 0 (no reply implemented); the pre-auth ping subtest already closed with 4401.
Status: PASS

### GREEN
Scenario/method: The same tests pass; `go test -count=1 ./...` green. Coordinator: integration suite, `go test -race` for `realtime` and `httpapi` in the `golang:1.27` container, `cd protocol && go test ./...`.
Actual: Executor: both subtests pass (two pongs keep hello.seq; next measurement advances seq once and precedes the next pong; a second subscriber receives only its own pong; malformed/unknown frames get no reply). Coordinator: `go build ./... && go vet ./...` ok; `go test -count=1 ./...` ok; `go test -count=1 -tags integration ./internal/httpapi/... ./internal/realtime/...` ok; `cd protocol && go test ./...` ok; `go test -race -count=3` for realtime, httpapi, edge in `golang:1.27` ok.
Status: PASS

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd backend && go build ./... && go vet ./...`
Result: PASS (coordinator rerun, exit 0)

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Base HEAD `a7dbc2f` (plan r3 coordinator artifacts uncommitted and unchanged during the run). Attempts: 1 (COMPLETED).
Scope: PASS — `backend/internal/realtime/hub.go`, `backend/internal/httpapi/task08_stream_test.go`, `protocol/realtime.md`, `docs/adr/0010-realtime.md`. No dependency or protected-file change.
Acceptance: D-021 / AC-012 extension PASS — pong enqueued for the requesting client only, under the hub lock via the shared non-blocking enqueue helper (overflow path unchanged); seq is the last allocated value and never incremented; only authenticated subscribed clients get replies; every inbound frame extends the 60 s read deadline; malformed/other types ignored; pre-auth ping still fails with 4401. Docs describe ping cadence, silence timer and pong.seq gap rule.
Task buildability gate: PASS. Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/low, D-019). Parent route inheritance: NO. Route assessment: FIT.
Verdict: PASS
