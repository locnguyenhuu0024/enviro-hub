# Task 13 — Flutter alert center and rule management

Status: PASS
Agent Role: implementation_executor
Executor Class: E2
Target Model: gpt-6.2-sol
Target Effort: low
Target Route: gpt-6.2-sol / low
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md` (r5)
Plan Steps: P13
Requirements: REQ-015
Acceptance Criteria: AC-016, AC-017

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=low`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: MATCH (macOS Codex CLI startup)
Requested Model: gpt-6.2-sol
Requested Effort: low
Observed Effective Model: gpt-6.2-sol
Observed Effective Effort: low

## 2. Objective

Build the Alert center (firing/resolved, detail with notification statuses, ack, firing badge), rule management (list, create, edit, delete, enable/disable) and the Telegram status/test action in Settings.

Done when: RED-010 then GREEN-010 proven, including a live CRUD integration test; build gate PASS.

## 3. Preconditions

Predecessors: T07 = PASS, T12 = PASS (Windows gate; Mac verification tracked in the plan), T06b = PASS.
Required decisions: D-001..D-023, C-001..C-011 (decision ledger).
Environment: Flutter 3.47.x on PATH; Chrome. (r2: Xcode-dependent steps are PENDING_MAC, see §12.) Docker running for the local stack. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `app/lib/**`, `app/test/**`, `app/integration_test/**`
- `app/lib/l10n/*.arb`
- `app/README.md`

New configuration files in this list are authorized under D-020 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger;
- add dependencies other than those named in spec §9 and this task;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. Alert center from `/api/v1/alerts` with paging and state filter; detail shows rule snapshot, values, times, notification deliveries; ack via POST; realtime `alert`/`alert_state` events update the lists; firing count badge in navigation.
2. Rules: list from `/api/v1/alert-rules`; the form follows REQ-006 validation on the client (metric from `/metrics` numeric only, node and sensor pickers from devices/latest, operator with automatic opposite recovery operator, hysteresis side check, durations as minutes in the UI stored as seconds, cooldown); server `errors[]` mapped to fields; 409 → reload and notify; confirm delete when the rule has an open alert.
3. Settings: show `telegram_configured`; 'Send test message' → 202 success / 409 not configured message.
4. Integration test on macOS against the local stack: create a rule, edit it, see it listed, delete it.

Invariants: INV-001..INV-007 as applicable. Do not invent missing product semantics; return BLOCKED with evidence. For implementation-internal gaps, choose the simplest option and record it in the report.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned actions UO-01..UO-05 are in spec §17. Report any newly discovered action in the same format.

## 8. Tests

See the RED/GREEN sections below and plan §7.

## 9. Mandatory Verification

### RED
Scenario/method: Widget tests first, observed failing: the form accepts a gt rule with recovery threshold above the threshold; a 409 on save is silently swallowed; deleting a rule with an open alert has no confirmation.
Actual: Coordinator ran `cd app && rtk flutter test --no-pub --reporter expanded test/alert_rules_test.dart` after the app navigation, rules list, and editor were wired, before the three safeguards were implemented. Exit 1, three expected failures at the hysteresis validation message, the 409 reload message, and the open-alert deletion confirmation. The coordinator ran this outside the executor sandbox because the Flutter launcher could not write its SDK cache.
Status: PASS (expected failures observed before GREEN)

### GREEN
Scenario/method: Widget tests green; `flutter test integration_test -d macos` CRUD test against the local stack — r2: PENDING_MAC; build gates pass.
Actual: Coordinator ran `cd app && rtk flutter test --no-pub --reporter expanded test/alert_rules_test.dart`: 5/5 passed, including all three RED-010 behavior assertions with the safeguards enabled. The final fixture uses one fake socket and deterministic startup and teardown. `rtk flutter analyze --no-pub`: no issues. `rtk flutter test --no-pub --reporter expanded`: 23/23 passed. `KEEP_STACK=0 rtk test bash app/integration_test/run_local.sh` exited 0 and covered the live dashboard and rule CRUD against the local stack.
Status: PASS

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command (r2): `cd app && flutter analyze && flutter test && flutter build web` (PENDING_MAC: `flutter build macos --debug && flutter build ios --simulator --no-codesign`)
Result: PASS. After the final integration test correction, the coordinator reran `rtk flutter analyze --no-pub`, `rtk flutter build web --no-pub`, `rtk flutter build macos --debug --no-pub` and `rtk flutter build ios --simulator --no-codesign --no-pub` from `app/`; each exited 0.

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Base HEAD `a970c2d`. Owning checkout and approval: plan r5, D-023. The coordinator verified E2 `gpt-6.2-sol` / `low` against the CLI startup route on each invocation.

- Scope: PASS. App source, English and Vietnamese localization, widget tests and macOS integration test. The app reuses the dashboard socket for alert activity and adds no dependency. The coordinator recorded plan, decision, task and telemetry updates separately.
- Acceptance: AC-016 PASS from GREEN-010. The widget tests cover hysteresis, version conflict reload, deletion confirmation, the realtime delivery refresh and acknowledgement, and both Telegram responses. AC-017 PASS from TEST-007, which proves live dashboard updates and UI rule CRUD with persisted backend state.
- Audit remediation: analyzer findings and widget harness timing were corrected and rerun. Two live CRUD attempts stopped at test locators during interaction and route transition. The corrected integration test passed with persisted-state assertions intact.
- Buildability: PASS on the final state. TEST-008 regression scripts passed at the same app runtime revision.

Verdict: PASS.

## 12. Coordinator Clarifications (plan r2, 2026-12-18; precedence: decision ledger > spec > this section > task body)

- CL-r2-1: Plan `PLAN-20261217-phase2-first-node-r2` (user-approved 2026-12-18) applies. Owning checkout is the Windows checkout. Environment: Flutter 3.47.5 / Dart 3.13.4, Chrome, Docker Desktop; no Xcode.
- CL-r2-2: Build gate on this host is `cd app && flutter analyze && flutter test && flutter build web`. `flutter build macos --debug`, `flutter build ios --simulator --no-codesign` and `flutter test integration_test -d macos` are PENDING_MAC: still write the integration test (and keep platform code macOS/iOS-correct), but do not run them; report them under `checks` as PENDING_MAC. Do not create a `windows/` platform folder.
- CL-r2-3: On Windows, `flutter pub get` may rewrite `app/macos/Flutter/GeneratedPluginRegistrant.swift` with CRLF line endings only. If its content is unchanged, restore it with no content change; never edit it by hand.
- CL-r3-4 (executor sandbox, user-authorized 2026-12-18): Flutter cannot start inside the Codex Windows `workspace-write` sandbox (process spawn of `where aapt` denied, error 5). The user authorized dispatching T12 and T13 with `--sandbox danger-full-access`. All task scope and forbidden-scope rules still apply: write only Allowed Scope paths, never read `.env*`/`secrets/` or other protected configuration, no Git state changes, no installs or system changes. The coordinator checks scope with `git status` before and after.
- CL-r5-1 (D-023): T13 now executes in the macOS owning checkout. The Windows-only sandbox exception does not apply. The coordinator owns the macOS/iOS builds and running TEST-007; the executor writes the CRUD integration test and verifies the widget scenarios and web build gate. D-022 is implemented by T06b and governs delivery detail and refresh behavior.
