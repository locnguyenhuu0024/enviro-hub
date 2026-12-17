# Implementation Plan: Phase 1 Foundation

Status: COMPLETE
Date: 2026-12-17
Tier: L
Specification: `docs/agents/specs/2026-12-17-phase1-foundation-design.md`
Decision Ledger: `docs/agents/decisions/2026-12-17-phase1-foundation-decisions.md`
Plan ID: `PLAN-20261217-phase1-foundation-r1`
Owning checkout: `D:/working/Ca Nhan/enviro-hub` @ `feature/phase1-foundation` (base `675142c`)

## 1. Objective

Implements: REQ-001…REQ-010. Acceptance: AC-001…AC-012.

## 2. Preconditions

Decisions: D-001…D-012, C-001…C-006.
Environment (user-owned, D-003): Go ≥ 1.23 on PATH; Docker Desktop running (needed from T02 integration tests onward). Codex CLI available for dispatch (present). Execution of T01 requires Go; T02–T05 require Docker.

## 3. Repository Impact

New files only (greenfield); no existing file is modified. Governance files (`AGENTS.md`, `CLAUDE.md`, `docs/agents/framework/**`, `.claude/**`, `scripts/ccb/**`) are never write surfaces. Project docs `README.md` and `docs/*.md` are not modified (run guide lives in `infrastructure/README.md`).

## 4. External Configuration / Environment Actions

See spec §17: user creates `.env` from `.env.example` with `<SET_BY_USER>` secrets; user installs Go and Docker. E2E verification in T05 is blocked until `.env` exists; T05 test scripts use an isolated test env file generated with throwaway random values under `secrets/` (gitignored), so automated E2E does not depend on the user's `.env`.

## Planning Workstream Decomposition

| Workstream | Material | Independently Analyzable | Reasoning Route | Agent Run | Status / Adoption |
|---|---|---|---|---|---|
| Frontend/UI | NO (out of scope) | — | N/A | N/A | N/A |
| Backend/API + data + protocol | YES | YES | R2 / Claude Opus 5.5 / medium (requested; effective unverifiable) | R2-001 | COMPLETE / USED |
| Infrastructure/runtime + security | YES | YES | R2 / Claude Opus 5.5 / medium (requested; effective unverifiable) | R2-002 | COMPLETE / USED |

Fan-out Required: YES · Required Reasoning Agents: 2 · Actual: 2 · Fan-out Compliance: PASS · Skip Reason: N/A
Cross-workstream synthesis: reconciled node_id regex (`{2,62}` + `svc-` reserved), payload caps (backend 8 KiB < broker 16 KiB), provisioning CLI dependency (`server node add` built in T02, used by T05 scripts), migrations via one-shot `migrate` service, simulator `--cred-dir`. Added `boot_counter` (D-005) to both protocol and ordering.

## 5. Dependency Graph

```text
P01 -> P02 -> P03 -> P05
P01 -> P04 -------> P05
```
Waves (CCB v0.10 allows one writer per checkout, so waves are serialized): T01 → T02 → T03 → T04 → T05. T04 is logically parallel-safe with T02/T03 but serialized by transport.

## 6. Ordered Implementation Steps

### P01 — Protocol contract and workspace
Implements REQ-001, AC-001. Files: `docs/adr/0001..0008-*.md`, `protocol/{go.mod, schemas/*.json, metric_types.json, mqtt-topics.md, openapi.yaml, fixtures/{valid,invalid}/**, protocol.go, protocol_test.go}`, `go.work`, `.gitignore`, `.gitattributes`.
Required: ADRs for D-005…D-012/C-001…C-006 (context/decision/consequences); schemas per REQ-001; `protocol.go` embeds schemas+registry and exposes `Validate(kind string, payload []byte) error` and `MetricTypes() ([]MetricType, error)`; table-driven tests over fixtures; each invalid fixture named `<kind>__<reason>.json`.
RED: `cd protocol && go test ./... -run TestInvalidFixtures` — every invalid fixture returns error (test must first be observed failing against a stub `Validate` returning nil). GREEN: `go test ./...` all valid fixtures pass.
Stop: schema cannot express a REQ-001 rule → BLOCKED with rule name (do not drop the rule; semantic rules like unit/registry may be enforced in Go in T02 and are listed in `mqtt-topics.md`).

### P02 — Backend persistence, registry, ingest, CLI
Implements REQ-002…REQ-005, AC-002…AC-005. Files: `backend/go.mod`, `backend/go.sum`, `backend/cmd/server/**`, `backend/internal/{config,protocol,registry,ingest,store,platform/db,platform/mqtt}/**`, `backend/migrations/*.sql`.
Required: goose embedded migrations (schema §6 + metric seed matching `protocol/metric_types.json`); `store.Ingest` single tx per REQ-002/REQ-004 with `ON CONFLICT` ordering predicate `(EXCLUDED.boot_counter, EXCLUDED.sequence) > (latest.boot_counter, latest.sequence)` and regression check against `nodes.max_boot_counter`; ingest pipeline per REQ-003 with counters (in-memory, exposed later by T03) and slog; paho subscriber `env/v1/nodes/+/+` QoS1, auto-ack disabled, ack after commit/reject; ingest-key pruning ticker (hourly, >7 days); CLI `serve`, `migrate up|down|status`, `node add|disable|list|reset-epoch`.
RED: integration tests (`go test -tags integration ./...`, testcontainers Postgres) for RED-002/003/004 and EDGE-016 observed failing first; unit tests for validation reasons. GREEN-002 valid ingest.
Stop: testcontainers cannot start (Docker absent) → BLOCKED_ENVIRONMENT.

### P03 — HTTP API and liveness
Implements REQ-006, REQ-007, AC-006, AC-007. Files: `backend/internal/{liveness,httpapi}/**`, wiring in `backend/cmd/server/**`, `backend/internal/store/*` (read queries only, additive).
Required: pure `liveness.Status`; handlers per OpenAPI; bearer middleware with `crypto/subtle`; problem+json; keyset cursor; `/healthz`, `/readyz`; `GET /api/v1/metrics/ingest` is NOT added (counters only logged) — keep API exactly as OpenAPI.
RED-005/006/007 then GREEN-003/004 via `httptest` + integration store tests.

### P04 — Node simulator
Implements REQ-008, AC-008. Files: `tools/node-simulator/{go.mod,go.sum,main.go,internal/**}`.
Required: payload generator pure functions per scenario (seeded RNG); publisher with per-node credentials and LWT; tests validate payloads via `protocol` module.
RED-008 then GREEN-005 (`go test ./...`).

### P05 — Infrastructure, scripts, E2E
Implements REQ-009, REQ-010, AC-009…AC-012. Files: `infrastructure/{docker-compose.yml, compose.test.yml, mosquitto/{mosquitto.conf,acl}, scripts/{provision-node.sh,revoke-node.sh,backup.sh,test-restore.sh,e2e.sh,security-test.sh}, README.md}`, `backend/Dockerfile`, `backend/.dockerignore`, `tools/node-simulator/Dockerfile`, `.env.example`.
Required: per REQ-009; backend image multi-stage → distroless nonroot; e2e.sh: generate throwaway secrets, `compose up -d --wait`, provision `sim-001..003`, run simulator 30 s, assert API latest via curl, restart stack and re-assert, backup + test-restore, teardown with volumes.
RED-009 (security-test.sh: anonymous connect refused, sim-001 → sim-002 topic not delivered) then GREEN-006 (e2e.sh exit 0).

## 7. Test and Verification Plan

| Test | Proves | Level | Command |
|---|---|---|---|
| TEST-001 | AC-001 | unit | `cd protocol && go test ./...` |
| TEST-002 | AC-002..005 | unit+integration | `cd backend && go test ./... && go test -tags integration ./...` |
| TEST-003 | AC-006..007 | unit+integration | same as TEST-002 (httpapi, liveness pkgs) |
| TEST-004 | AC-008 | unit | `cd tools/node-simulator && go test ./...` |
| TEST-005 | AC-009 | system | `bash infrastructure/scripts/security-test.sh` |
| TEST-006 | AC-010, AC-011 | E2E | `bash infrastructure/scripts/e2e.sh` |
| TEST-007 | AC-012 | static | `git status --short --ignored` + grep for placeholder violations in tracked files |

Inner loop: narrowest `go test -run`. Formal checkpoint: RED then GREEN once per task. Task ceiling: V2 (T05: V3). Final integration ceiling: V4 = all module tests + integration + e2e once. Full-suite ownership: CODEX_ONCE at T05 then coordinator rerun during final audit (no CI exists).
External verification: none (Linux firewall/bind on target server is a documented manual step, not a completion gate).

## 8. Migration / Data Plan

Greenfield `0001_init.sql` + `0002_seed_metric_types.sql`; goose down supported; verified on testcontainers Postgres 17.

## 9. Performance Verification

N/A — no performance requirement in Phase 1.

## 10. Risks

| ID | Risk | Impact | Detection | Mitigation |
|---|---|---|---|---|
| RISK-001 | Go/Docker not installed | blocks all tasks | preflight `go version`, `docker info` | user D-003 |
| RISK-002 | testcontainers flakiness on Windows | false failures | repeated run | wait strategies; compose-based fallback in T05 |
| RISK-003 | Plaintext MQTT on LAN | credential sniffing | — | accepted (D-009); bind localhost default |
| RISK-004 | CRLF in scripts/conf on Windows | Mosquitto/sh break | e2e | `.gitattributes` in T01 |
| RISK-005 | Firmware boot_counter not yet implemented | protocol mismatch later | firmware phase | documented in ADR + topics doc |

## 11. Rollout / Rollback

Feature branch only; no deployment. Rollback = discard branch (needs user Git authorization).

## 12. Decision/Assumption Dependency Registry

| Decision | Used By | Invalidated By |
|---|---|---|
| D-005 boot_counter | P01, P02, P04 | change of ordering decision |
| D-006 whole-message reject | P02 | partial-accept decision |
| D-007 registration | P02, P05 | auto-registration decision |
| D-008 token | P03, P05 | JWT now |
| D-010 stack | all | library change |

## 13. Task Decomposition

| Task | Steps | REQ/AC | Depends | Class | Route | Allowed Write Surface |
|---|---|---|---|---|---|---|
| T01 | P01 | REQ-001 / AC-001 | — | E2 | gpt-6.2-sol / low | `docs/adr/**`, `protocol/**`, `go.work`, `.gitignore`, `.gitattributes` |
| T02 | P02 | REQ-002..005 / AC-002..005 | T01 | E4 | gpt-6.2-sol / high | `backend/**` except `backend/internal/{httpapi,liveness}/**`, `backend/Dockerfile` |
| T03 | P03 | REQ-006..007 / AC-006..007 | T02 | E3 | gpt-6.2-sol / medium | `backend/internal/{httpapi,liveness}/**`, `backend/cmd/server/**`, `backend/internal/store/**` (additive), `backend/go.mod`, `backend/go.sum` |
| T04 | P04 | REQ-008 / AC-008 | T01 | E3 | gpt-6.2-sol / medium | `tools/node-simulator/**` except Dockerfile |
| T05 | P05 | REQ-009..010 / AC-009..012 | T02, T03, T04 | E3 | gpt-6.2-sol / medium | `infrastructure/**`, `backend/Dockerfile`, `backend/.dockerignore`, `tools/node-simulator/Dockerfile`, `.env.example` |

Five tasks (Tier L ceiling) because write surfaces and verification paths differ (pure schema tests, DB integration, HTTP, separate module, Docker system tests).

### Task Buildability Plan

| Task | Required | Build unit | Command | Strategy |
|---|---|---|---|---|
| T01 | YES | `protocol` module | `cd protocol && go build ./... && go vet ./...` | self-contained |
| T02 | YES | `backend` module | `cd backend && go build ./... && go vet ./...` | self-contained |
| T03 | YES | `backend` module | same | additive |
| T04 | YES | `tools/node-simulator` | `cd tools/node-simulator && go build ./... && go vet ./...` | self-contained |
| T05 | YES | images + compose | `docker compose -f infrastructure/docker-compose.yml --env-file secrets/test.env build && docker compose ... config -q` | self-contained |

## 14. Completion Gate

- [x] planning workstream coverage gate PASS
- [x] every task PASS
- [x] buildability gates PASS
- [x] no compile-coupled broken boundary
- [x] every AC has evidence
- [x] RED before GREEN everywhere
- [x] final V4 integration observed
- [x] final diff matches scope
- [x] final integration audit PASS
- [x] no pre-existing protected file read/modified
- [x] external actions reported

## 15. Change Log

| Revision | Change | Reason |
|---|---|---|
| 2 | D-013 transport; C-007..C-011 contract completions; T04 executed before T02 | Executor BLOCKED findings and Docker availability; all within approved scope |

## 16. Final Integration Audit (2026-12-17)

Final build (all modules): `go build ./... && go vet ./... && go test ./...` in protocol, backend, tools/node-simulator — exit 0; backend `go test -tags integration ./...` against PostgreSQL 17 — exit 0; `docker compose config -q` OK; security-test.sh and e2e.sh exit 0. No tracked file modified (`git diff --stat` empty). Verdict: PASS.
