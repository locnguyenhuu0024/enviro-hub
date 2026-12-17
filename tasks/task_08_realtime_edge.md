# Task 08 — Realtime WebSocket and HTTP edge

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
Plan Steps: P08
Requirements: REQ-010, REQ-011
Acceptance Criteria: AC-011, AC-012, AC-020 (docs part)

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=medium`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: PENDING
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: PENDING
Observed Effective Effort: PENDING

## 2. Objective

Add the `/api/v1/stream` WebSocket hub with the liveness watcher, and the HTTP edge: CORS allowlist, trusted-proxy client IP, failed-auth limiter, same-origin static web serving. Document the realtime contract, the ADRs and the Phase 2 operations guide.

Done when: RED-006/RED-007 then GREEN-006/GREEN-007 proven; `go test -race` clean; build gate PASS.

## 3. Preconditions

Predecessors: T06 = PASS, T07 = PASS
Required decisions: D-001..D-020, C-001..C-011 (decision ledger).
Environment: Go >= 1.23 on PATH; Docker running (integration tests via the Phase 1 harness, `-tags integration`). Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `backend/internal/realtime/**` (new)
- `backend/internal/edge/**` (new: cors, clientip, limiter, static)
- `backend/internal/httpapi/**`, `backend/internal/config/**`, `backend/internal/alerting/**` (wiring of broadcasts only)
- `backend/cmd/server/**`
- `backend/go.mod`, `backend/go.sum`: ONLY via `cd backend && go get github.com/gorilla/websocket@v1.5.3` (D-020)
- `protocol/realtime.md` (new), `protocol/openapi.yaml` (document `/api/v1/stream` handshake responses 101/401/403/429)
- `docs/adr/0010-realtime.md`, `docs/adr/0011-public-exposure.md` (new)
- `infrastructure/README.md` (append a "Phase 2" section: env variables, Telegram setup, web build + WEB_DIR, Cloudflare Tunnel notes; reference UO-01..UO-04 without secrets)

New configuration files in this list are authorized under D-020 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger;
- add dependencies other than those named in spec §9 and this task;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. Middleware order: CORS → client IP → limiter-aware auth → routes. CORS per REQ-010 (`CORS_ALLOWED_ORIGINS`; preflight 204 without a token for allowed origins; no headers otherwise).
2. Client IP: `CF-Connecting-IP` only when `RemoteAddr` is inside `TRUSTED_PROXY_CIDRS`; otherwise `RemoteAddr`. Limiter per C-008 (10 failures / 10 min → 429 + `Retry-After` for 15 min; counts REST and WebSocket auth failures; in-memory; bounded map with eviction).
3. Static: when `WEB_DIR` is set, serve files at `/` with SPA fallback to `index.html` for non-`/api` GET paths without a matching file; `Cache-Control: no-cache` on `index.html`; prevent path traversal. When unset, Phase 1 behaviour.
4. Realtime hub per REQ-011: exact-path auth exemption for `/api/v1/stream`; origin check (same-origin `scheme://Host`, considering `X-Forwarded-Proto` only from trusted proxies, or an allowlisted origin); header or first-message auth within 5 s (constant-time); close codes 4401/4429/4008; max 32 clients; 4 KiB inbound limit; ping 25 s / read deadline 60 s; envelope `{v,type,epoch,seq,ts,data}`; per-client 256 buffer with a 10 s write deadline; never block publishers.
5. Producers: `measurement` from ingest `OnCommitted` (`LatestAdvanced` only); `liveness` from a 10 s watcher diffing the computed state per node (reuse `liveness.Status`); `alert`/`alert_state` from the engine `OnTransition`; `rule` from the REST handlers; `acked` from ack.
6. `protocol/realtime.md` documents the contract and the client snapshot/merge algorithm (spec REQ-014) for the app.

Invariants: INV-001..INV-007 as applicable. Do not invent missing product semantics; return BLOCKED with evidence. For implementation-internal gaps, choose the simplest option and record it in the report.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned actions UO-01..UO-05 are in spec §17. Report any newly discovered action in the same format.

## 8. Tests

See the RED/GREEN sections below and plan §7.

## 9. Mandatory Verification

### RED
Scenario/method: Tests first, observed failing: `/api/v1/devices` without a token after the exemption → must be 401; a disallowed origin preflight → no ACAO header; a spoofed `CF-Connecting-IP` from an untrusted peer → limiter keys on RemoteAddr; no auth frame within 5 s → close 4401; a slow client (never reads) → ingest broadcast call returns immediately and the client is closed with 4008; an out-of-order ingest (no `LatestAdvanced`) → no measurement broadcast; path traversal `/../` under WEB_DIR → 404.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: Allowed-origin preflight → 204 with headers; the 11th failure → 429 with Retry-After; WEB_DIR serves `index.html` and the SPA fallback; WebSocket: auth → `hello`, then ingest a newer message → `measurement` with seq = hello.seq + 1; a liveness transition at 3× interval broadcast; an engine fire → `alert`. `go test -race ./internal/realtime/... ./internal/edge/...` plus the full backend unit and integration suites; `bash infrastructure/scripts/security-test.sh` still passes.
Actual: PENDING
Status: PENDING

Verification ceiling: V3

### Task Buildability Gate

Required: YES
Exact build command: `cd backend && go build ./... && go vet ./...`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).
If `go get github.com/gorilla/websocket@v1.5.3` cannot resolve (offline cache miss), return BLOCKED_ENVIRONMENT with the exact error; do not choose another library.

## 11. Coordinator Audit

PENDING
