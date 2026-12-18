# Implementation Plan: Phase 2 — First node and UI

Status: APPROVED (r4 scope and acceptance approved 2026-12-18; r5 checkout transfer confirmed 2026-12-18)
Date: 2026-12-17
Tier: L
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Decision Ledger: `docs/agents/decisions/2026-12-17-phase2-first-node-decisions.md`
Plan ID: `PLAN-20261217-phase2-first-node-r5` (r4 product scope, acceptance criteria, and executor routes carry forward)
Owning checkout: `/Users/locnguyen/projects/enviro-hub` (macOS) @ `feature/phase2-first-node` (base `8b794af`, resumed at `a970c2d`). The user confirmed the transfer from Windows and that no T13 executor remains active there. See D-023.

## 1. Objective

Implements: REQ-001…REQ-016. Acceptance: AC-001…AC-020.

## 2. Preconditions

- Decisions: D-001…D-018 (user), D-019 and D-020 (approved with this plan), C-001…C-011.
- Environment:
  - Go 1.27.1, Docker 29.8.2 (OrbStack), Flutter 3.47.5, Xcode 27, PlatformIO 6.2.0: present.
  - Android toolchain has a `flutter doctor` warning, so the APK build is best-effort.
  - The Codex CLI is present for dispatch.
  - r2 (Windows owning checkout): Go 1.27.5, Docker Desktop 29.10.2, Flutter 3.47.5 (Dart 3.13.4), PlatformIO Core 6.2.0, MinGW-w64 gcc 16.2, Chrome. No Xcode, no Android toolchain, no Visual Studio C++ workload, no cgo for `go test -race` on the host (race runs in the official `golang:1.27` container).
- Repository: clean tree on `feature/phase2-first-node`, apart from these planning artifacts.

## 3. Repository Impact

| Area | Paths | Change |
|---|---|---|
| Backend | `backend/internal/{store,ingest,httpapi,config}/**`, `backend/cmd/server/**` | MODIFY (additive) |
| Backend | `backend/internal/{alerting,notify/telegram,realtime,edge}/**`, `backend/migrations/00003_alerts.sql`, `00004_seed_default_rule.sql` | ADD |
| Protocol | `protocol/openapi.yaml` | MODIFY (additive) |
| Protocol | `protocol/realtime.md`, `protocol/fixtures/valid/*__fw-*.json` | ADD |
| Docs | `docs/adr/0009-alert-rules-engine.md`, `0010-realtime.md`, `0011-public-exposure.md`, `infrastructure/README.md` (Phase 2 section) | ADD / MODIFY |
| Firmware | `firmware/**` | ADD |
| App | `app/**` | ADD |

Explicitly not modified by agents: `.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`, `secrets/**`, `AGENTS.md`, `CLAUDE.md`, `docs/agents/framework/**`, `.claude/**`, `scripts/ccb/**`. `backend/go.mod`/`go.sum` change only in T08, per D-020.

## 4. External Configuration / Environment Actions

UO-01…UO-05 are defined in spec §17. None blocks unit or integration verification. They block only:
- AC-009: live Telegram (needs UO-02);
- AC-019: full-stack end-to-end in compose (needs UO-03);
- AC-004: hardware-in-loop (needs UO-05 and the physical node).

## Planning Workstream Decomposition

| Workstream | Material | Independently Analyzable | Reasoning Route | Agent Run | Status / Adoption |
|---|---|---|---|---|---|
| Firmware/embedded | YES | YES | R2 / Claude Opus 5.5 / medium (requested; effective unverifiable) | R2-P2-FW | COMPLETE / USED |
| Backend/API + data + realtime + security | YES | YES | R2 / Claude Opus 5.5 / medium (requested; effective unverifiable) | R2-P2-BE | COMPLETE / USED |
| Frontend/Flutter | YES | YES | R2 / Claude Opus 5.5 / medium (requested; effective unverifiable) | R2-P2-FE | COMPLETE / USED |

- Fan-out Required: YES
- Required Reasoning Agents: 3
- Actual Reasoning Agents: 3
- Fan-out Compliance: PASS
- Skip Reason: N/A

Cross-workstream synthesis:
- **Sensor identity:** the DHT11 sensor id is `dht11` (D-010), used by the firmware and by the seeded rule.
- **Quality semantics:** shared by firmware, rule engine and app (C-001, C-002). The firmware analysis found that `out_of_range` must be evaluable, otherwise a box dried below 20 % never recovers.
- **WebSocket contract:** taken from the backend proposal, with first-message auth and per-process `epoch` + `seq`. The app's merge rule and snapshot algorithm match it.
- **Same-origin serving and Cloudflare Tunnel:** after the user's answers, CORS is needed only for development, and the WebSocket origin check accepts the same origin.
- **Overview endpoint:** the app's request for an aggregate overview endpoint was declined (C-009).
- **Charts:** the app's request for downsampled history became `/series` (C-007).
- **Metric registry:** the app's request for a registry endpoint became `/metrics`.
- **Contract gaps** in `architecture.md` §6 (missing `boot_counter`/`time_quality`) are noted. The schemas win, and the docs are not changed in Phase 2.

## 5. Dependency Graph

```text
P06 (BE data/REST) ──> P07 (engine+Telegram) ──┐
        └────────────> P08 (realtime+edge) ────┼──> P12 (app dashboard/realtime) ──> P13 (app alerts/rules)
P09 (FW core) ──> P10 (FW platform/app)        │                                         ▲
P11 (app foundation) ──────────────────────────┴─────────────────────────────────────────┘
```

Execution order (CCB v0.10 allows one writer per checkout, so execution is serial):

**T06 → T09 → T11 → T07 → T08 → T10 → T08b → T12 → T06b → T13** (r3 inserts T08b, D-021; r4 inserts T06b, D-022)

The three foundation tasks run first, so a failure in any stack surfaces early.

## 6. Ordered Implementation Steps

Detailed executor contracts live in the task files. In summary:

- **P06 — Backend alert data, REST reads, OpenAPI** (REQ-005, 006, 009; AC-005, 006, 010):
  - store `LatestAdvanced` and the ingest hook;
  - migrations 00003/00004;
  - rules CRUD;
  - alerts list/get/ack (read-only data until P07 produces events);
  - `/metrics`, `/system`, `/series`;
  - Telegram config parsing (fail on half-configured) and the test-delivery endpoint writing an outbox row;
  - OpenAPI;
  - ADR-0009 (data part).
- **P07 — Rule engine + Telegram worker** (REQ-007, 008; AC-007, 008):
  - `internal/alerting` state machine with a fake clock;
  - `internal/notify/telegram` worker, retry and secret hygiene;
  - wiring in `serve`;
  - ADR-0009 (completed).
- **P08 — Realtime + HTTP edge** (REQ-010, 011; AC-011, 012):
  - `internal/realtime` hub, `/api/v1/stream` and the liveness watcher;
  - `internal/edge` with CORS, client IP, limiter and static `WEB_DIR` serving;
  - broadcasting from ingest and engine;
  - `protocol/realtime.md`;
  - ADR-0010 and ADR-0011;
  - the Phase 2 section of `infrastructure/README.md`.
- **P09 — Firmware core** (REQ-001..003, REQ-004 logic; AC-001..003):
  - PlatformIO project skeleton with three envs;
  - pure core (payload, quality, backoff, outbox, boot counter, time format, config check);
  - native tests;
  - goldens in `protocol/fixtures/valid/`.
- **P10 — Firmware platform and drybox app** (REQ-002, 004; AC-001, 004):
  - storage implementations, Wi-Fi, MQTT link, NTP, DHT11 driver, board shims, `main.cpp`;
  - `firmware/README.md` with the hardware checklist.
- **P11 — App foundation** (REQ-012, 013, 016; AC-013, 014, 018):
  - `flutter create`, platform files, packages;
  - core API client, config/credential store, metric registry and formatter, liveness, shared state views;
  - theme and l10n;
  - router and shell;
  - Settings;
  - `app/README.md`.
- **P12 — App dashboard, detail, history, realtime** (REQ-014; AC-015, 017):
  - Overview, Device detail, History (raw + series);
  - realtime client (WebSocket + snapshot/merge/gap/lifecycle);
  - macOS integration test against the local stack.
- **P13 — App alert center and rules** (REQ-015; AC-016, 017):
  - Alert center and ack;
  - rules list and form;
  - Telegram status and test in Settings;
  - integration test of the rule CRUD.

## 7. Test and Verification Plan

| Test | Proves | Level | Command |
|---|---|---|---|
| TEST-001 | AC-001..003 | unit/build | `cd firmware && pio test -e native && pio run -e drybox_esp8266 -e drybox_esp32` |
| TEST-002 | AC-002 | schema | `cd protocol && go test ./...` |
| TEST-003 | AC-005, 006, 010 | unit + integration | `cd backend && go build ./... && go vet ./... && go test ./... && go test -tags integration ./...` |
| TEST-004 | AC-007, 008 | unit + integration + race | TEST-003 + `go test -race ./internal/alerting/... ./internal/notify/...` |
| TEST-005 | AC-011, 012 | unit + integration + race | TEST-003 + `go test -race ./internal/realtime/... ./internal/edge/...` |
| TEST-006 | AC-013, 014, 016, 018 | unit/widget/build | From `app/`: `flutter analyze`, `flutter test`, `flutter build web`, `flutter build macos --debug`, `flutter build ios --simulator --no-codesign`, and best-effort `flutter build apk --debug`. On r5 macOS, use `--no-pub` with the existing package resolution. |
| TEST-007 | AC-015, 017 | integration (macOS) | `KEEP_STACK=0 bash app/integration_test/run_local.sh` from the repo root. The script starts the simulator and disposable Compose stack, passes the generated credential through the test process environment, and cleans up its containers and volumes (D-024). |
| TEST-008 | Phase 1 regression | integration | `bash infrastructure/scripts/security-test.sh && bash infrastructure/scripts/e2e.sh` (final integration) |
| TEST-009 | AC-019 | E2E | Coordinator-run simulator plus a short-duration rule. Fake Telegram via `TELEGRAM_API_BASE_URL`. Needs UO-03; otherwise reported as pending. |

- Verification ladder: task ceiling V2 (V3 for T07 and T08 because of the shared ingest path). Final integration ceiling: V4 (all Go modules, the full app test suite, both Phase 1 scripts).
- Escalate when an ingest-path change touches Phase 1 tests, or when a race appears.
- Full-suite ownership: CODEX_ONCE per task, plus a coordinator rerun at the final audit. There is no CI.
- Hardware-in-loop (AC-004) and live Telegram (AC-009) are user-executed. Evidence required back: the checklist results and confirmation that the message was received. Completion of the corresponding AC is blocked until supplied. Other ACs are not blocked.
- D-024 authorizes the repository test scripts for TEST-007 and TEST-008 to create one-time test credentials and clean up their disposable Docker volumes. Confirm the Docker project is empty before starting the scripts.

## 8. Migration / Data Plan

Two additive goose migrations.
- Forward: create the alert tables, then seed one rule.
- Down: delete the seed, then drop the tables in reverse FK order.
- Verified by integration tests running up, then down, then up.
- No Phase 1 table is altered.

## 9. Performance Verification

N/A — no performance target. Bounded buffers are verified functionally.

## 10. Risks

| Risk ID | Risk | Mitigation |
|---|---|---|
| RISK-001 | Plaintext LAN HTTP/MQTT | Accepted (D-013, P1/D-009). Public access only via the HTTPS tunnel. |
| RISK-002 | Web remembered token readable by injected script | Session-scoped by default, with a warning (D-014). |
| RISK-003 | `go get` of gorilla/websocket needs the network | Stop condition in T08. Fallback: the user authorizes network access. |
| RISK-004 | Android toolchain warning | APK gate best-effort, reported. |
| RISK-005 | DHT11 ±5 % RH makes the 28–30 band narrow, so alerts may flap | 60 min dwell, 10 min recovery, 600 s cooldown. Documented. |
| RISK-006 | ESP8266 behaviour unverifiable without the user | `BLOCKED_HARDWARE` reported honestly. Native tests and builds as automated evidence. |
| RISK-007 | Docker userland proxy hides client IPs (OrbStack) | Limiter still works per perceived IP. Documented in ADR-0011. |
| RISK-008 | Library/toolchain drift (PlatformIO platform, pub packages) | Exact pins. Lockfiles generated by the tools. |

## 11. Rollout / Rollback

See spec §18.

## 12. Decision/Assumption Dependency Registry

| Decision | Used By | Invalidated By |
|---|---|---|
| D-010 `dht11` | T06 seed, T09/T10 | The user renames the sensor |
| D-017/D-018 tunnel + limiter | T08 | Cloudflare Access adopted instead |
| D-020 config authority | T06–T13 | User revokes |
| C-001/C-002 quality | T07, T09, T11 | — |

## 13. Task Decomposition

The plan has 8 tasks, above the Tier-L target of 2–5. Justification: three independent technology stacks, each with its own build unit and verification path. Within each stack the split follows failure-independent contracts: backend data vs engine vs realtime/edge, firmware core vs platform, app foundation vs dashboard vs alerts. Merging further would create tasks that need different reviewers and different evidence.

| Task | Plan Step | Requirements / AC | Depends On | Executor Class | Allowed Write Surface (summary) |
|---|---|---|---|---|---|
| T06 | P06 | REQ-005/006/009, AC-005/006/010 | — | E3 Sol/medium | `backend/internal/{store,ingest,httpapi,config}/**`, `backend/migrations/0000{3,4}_*.sql`, `backend/cmd/server/**`, `protocol/openapi.yaml`, `docs/adr/0009-*` |
| T07 | P07 | REQ-007/008, AC-007/008 | T06 | E4 Sol/high | `backend/internal/{alerting,notify}/**`, `backend/internal/store/alerts*.go`, `backend/cmd/server/**`, `docs/adr/0009-*` |
| T08 | P08 | REQ-010/011, AC-011/012 | T06, T07 | E3 Sol/medium | `backend/internal/{realtime,edge}/**`, `backend/internal/{httpapi,config,alerting}/**` (wiring), `backend/cmd/server/**`, `backend/go.mod`, `backend/go.sum` (go get only), `protocol/realtime.md`, `protocol/openapi.yaml`, `docs/adr/001{0,1}-*`, `infrastructure/README.md` |
| T08b | P08 (r3) | REQ-011, REQ-014 (D-021), AC-012 | T08 | E2 Sol/low | `backend/internal/realtime/**`, `backend/internal/httpapi/*stream*_test.go`, `protocol/realtime.md`, `docs/adr/0010-realtime.md` |
| T06b | P06 (r4) | REQ-009, REQ-015 (D-022), AC-010/016 | T06, T07 | E2 Sol/low | `backend/internal/store/alerts*.go`, `backend/internal/httpapi/alerts*.go` + tests, one assertion in `task06_integration_test.go` (CL-T06b-1), `protocol/openapi.yaml` |
| T09 | P09 | REQ-001..004 (logic), AC-001..003 | — | E3 Sol/medium | `firmware/**` (core, test, skeleton), `protocol/fixtures/valid/*__fw-*.json` |
| T10 | P10 | REQ-002/004, AC-001/004 | T09 | E4 Sol/high | `firmware/**` |
| T11 | P11 | REQ-012/013/016, AC-013/014/018 | — | E3 Sol/medium | `app/**` |
| T12 | P12 | REQ-014, AC-015/017 | T08, T08b, T11 | E3 Sol/medium | `app/**` |
| T13 | P13 | REQ-015, AC-016/017 | T07, T12, T06b | E2 Sol/low | `app/**` |

### Task Buildability Plan

| Task | Required | Build Unit | Command | Boundary Strategy |
|---|---|---|---|---|
| T06 | YES | backend module | `cd backend && go build ./... && go vet ./...` | self-contained |
| T07 | YES | backend module | same | self-contained |
| T08 | YES | backend module | same | self-contained |
| T08b | YES | backend module | same | self-contained |
| T06b | YES | backend module | same | self-contained |
| T09 | YES | firmware project | `cd firmware && pio run -e drybox_esp8266 -e drybox_esp32 && pio test -e native` | self-contained (minimal `main.cpp` stub that compiles) |
| T10 | YES | firmware project | same | self-contained |
| T11 | YES | app | `cd app && flutter analyze && flutter build web && flutter build macos --debug && flutter build ios --simulator --no-codesign` | self-contained |
| T12 | YES | app | r2: `cd app && flutter analyze && flutter test && flutter build web` (macOS/iOS builds PENDING_MAC) | self-contained |
| T13 | YES | app | TEST-006 on macOS | self-contained |

## 14. Completion Gate

- [x] planning workstream coverage gate PASS
- [x] every task PASS
- [x] every code-producing task passed its buildability gate
- [x] no compile-coupled broken boundaries
- [x] every AC has evidence, or is reported as pending user action (AC-004, AC-009, AC-019)
- [x] RED precedes GREEN in every task
- [ ] final integration (TEST-008, plus TEST-009 when UO-03 is applied) PASS
- [x] final diff matches approved scope
- [ ] no protected configuration file read or modified by an agent outside D-020 and the disposable test script exception in D-024
- [ ] UO-01…05 reported
- [x] r2 PENDING_MAC items verified on macOS: macOS debug and iOS simulator builds, plus both TEST-007 scenarios on the local disposable stack

### r5 coordinator verification

- App: 23/23 tests passed, including the five focused T13 widget tests. Analyzer found zero issues. Web, macOS debug, iOS simulator, and Android debug builds succeeded with `--no-pub`.
- TEST-007: `KEEP_STACK=0 rtk test bash app/integration_test/run_local.sh` exited 0 after both the live dashboard and persisted rule CRUD scenarios. Two earlier runs exposed test locator issues that were corrected inside the integration test.
- TEST-008: `KEEP_STACK=0 rtk test bash infrastructure/scripts/security-test.sh` and `KEEP_STACK=0 rtk test bash infrastructure/scripts/e2e.sh` exited 0.
- Backend, protocol, and simulator: `rtk go build ./...`, `rtk go vet ./...`, and `rtk go test ./...` exited 0 in each module. In `backend/`, `env -u TEST_DATABASE_URL rtk go test -tags integration ./...` passed 152 tests against disposable PostgreSQL.
- Firmware: `pio test -e native` passed 20/20 cases, and `pio run -e drybox_esp8266 -e drybox_esp32` exited 0.
- The Go workspace build created an untracked `go.work.sum`. The coordinator removed it with explicit user authorization and without inspecting its contents.
- Pending acceptance evidence: AC-004 physical node, AC-009 live Telegram, and AC-019 full-stack E2E after UO-03. The operator-owned actions and validation steps are in spec §17.

## 15. Change Log

| Revision | Change | Reason |
|---|---|---|
| r1 | Initial plan | Phase 2 planning |
| r5 | Records the transfer of ownership to the macOS checkout for T13 and final verification (D-023). The r4 implementation scope and acceptance criteria carry forward. | User confirmation on 2026-12-18 |
| r4 | Adds D-022 (delivery statuses on `GET /api/v1/alerts/{id}`) and task T06b (E2 Sol/low) before T13. | T13 attempt 1 BLOCKED: REQ-015 data missing from the API; approved by the user 2026-12-18 |
| r3 | Adds D-021 (application-level ping/pong on `/api/v1/stream`) and task T08b (E2 Sol/low) before T12; T12 depends on T08b. | T12 attempt 1 BLOCKED: browsers cannot observe control pings; approved by the user 2026-12-18 |
| r2 | Owning checkout moved to Windows; T12/T13 build gate becomes `flutter analyze && flutter test && flutter build web`; macOS/iOS builds and the macOS integration test (TEST-007, AC-017 live part) become PENDING_MAC, run on a Mac before merge. Code scope, ACs, executor routes unchanged. | Windows host has no Xcode; approved by the user 2026-12-18 |
