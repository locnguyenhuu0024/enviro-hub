# Task 12 — Flutter dashboard, device detail, history and realtime client

Status: READY
Agent Role: implementation_executor
Executor Class: E3
Target Model: gpt-6.2-sol
Target Effort: medium
Target Route: gpt-6.2-sol / medium
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md` (r2)
Plan Steps: P12
Requirements: REQ-014 (plus REQ-013/016 applied)
Acceptance Criteria: AC-015, AC-017

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=medium`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: PENDING
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: PENDING
Observed Effective Effort: PENDING

## 2. Objective

Build Overview, Device detail and History screens and the realtime client (WebSocket per `protocol/realtime.md` with snapshot, merge, gap detection and lifecycle).

Done when: RED-009 then GREEN-009 proven; the macOS integration test is written (run PENDING_MAC, plan r2); build gate PASS.

## 3. Preconditions

Predecessors: T08 = PASS, T11 = PASS
Required decisions: D-001..D-020, C-001..C-011 (decision ledger).
Environment: Flutter 3.47.x on PATH; Chrome. (r2: Xcode-dependent steps are PENDING_MAC, see §12.) Docker running for the local stack. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `app/lib/**`, `app/test/**`, `app/integration_test/**`
- `app/pubspec.yaml` only through `flutter pub add` of packages already listed in T11 (none new expected)
- `app/README.md`
- `app/integration_test/run_local.sh` (new helper that starts the Phase 1 compose test stack and the simulator with a generated throwaway token, never printing it)

New configuration files in this list are authorized under D-020 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger;
- add dependencies other than those named in spec §9 and this task;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. Overview: device cards from `GET /devices` + `/latest` per device (C-009), liveness badge, freshness, RSSI; pagination beyond 50 devices.
2. Device detail: sensors and metrics grouped by sensor, device health section.
3. History: 1 h raw `/history` (follow the cursor up to 5 pages, then show 'partial'); 24 h `/series` bucket 300; 7 d bucket 1800; sensor_error gaps, never zero; local-time axis; a semantic summary (min/max/last).
4. Realtime client per REQ-014 and `protocol/realtime.md`: auth frame, `hello` → buffer → REST snapshot reload → apply buffered events; merge by `(boot_counter, sequence)` then `received_at`; epoch change or seq gap → one debounced reload; silence > 2 × heartbeat → reconnect; backoff 1→30 s ±20 % with reset after 60 s stable; banner states and 'Retry now'; lifecycle rules for mobile/web/macOS. Live append only when the range ends at now; series refresh every 5 min.
5. Integration test on macOS: with the local stack and the simulator, the overview shows `sim-*` devices with live updates arriving over WebSocket.

Invariants: INV-001..INV-007 as applicable. Do not invent missing product semantics; return BLOCKED with evidence. For implementation-internal gaps, choose the simplest option and record it in the report.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned actions UO-01..UO-05 are in spec §17. Report any newly discovered action in the same format.

## 8. Tests

See the RED/GREEN sections below and plan §7.

## 9. Mandatory Verification

### RED
Scenario/method: Unit tests first, observed failing: an older `(boot, seq)` reading overwrites a newer one; a seq gap or new epoch does not trigger exactly one reload; backoff exceeds 30 s or lacks jitter; buffered events during the snapshot are lost; history renders sensor_error as 0.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: Unit and widget tests green with a fake realtime source; `flutter test integration_test -d macos` against the local stack (AC-017 live part) — r2: PENDING_MAC; build gates pass.
Actual: PENDING
Status: PENDING

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command (r2): `cd app && flutter analyze && flutter test && flutter build web` (PENDING_MAC: `flutter build macos --debug && flutter build ios --simulator --no-codesign`)
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

PENDING

## 12. Coordinator Clarifications (plan r2, 2026-12-18; precedence: decision ledger > spec > this section > task body)

- CL-r2-1: Plan `PLAN-20261217-phase2-first-node-r2` (user-approved 2026-12-18) applies. Owning checkout is the Windows checkout. Environment: Flutter 3.47.5 / Dart 3.13.4, Chrome, Docker Desktop; no Xcode.
- CL-r2-2: Build gate on this host is `cd app && flutter analyze && flutter test && flutter build web`. `flutter build macos --debug`, `flutter build ios --simulator --no-codesign` and `flutter test integration_test -d macos` are PENDING_MAC: still write the integration test (and keep platform code macOS/iOS-correct), but do not run them; report them under `checks` as PENDING_MAC. Do not create a `windows/` platform folder.
- CL-r2-3: On Windows, `flutter pub get` may rewrite `app/macos/Flutter/GeneratedPluginRegistrant.swift` with CRLF line endings only. If its content is unchanged, restore it with no content change; never edit it by hand.
