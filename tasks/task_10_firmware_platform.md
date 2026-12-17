# Task 10 — Firmware platform layer, drybox app and hardware checklist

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
Plan Steps: P10
Requirements: REQ-001, REQ-002, REQ-003, REQ-004
Acceptance Criteria: AC-001, AC-004

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=high`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: PENDING
Requested Model: gpt-6.2-sol
Requested Effort: high
Observed Effective Model: PENDING
Observed Effective Effort: PENDING

## 2. Objective

Implement the platform layer and the drybox application on top of the T09 core: storage, Wi-Fi, MQTT link, NTP, DHT11 driver, board shims and `main.cpp`. Provide `firmware/README.md` with flashing, provisioning and the hardware-in-loop checklist.

Done when: Both board builds and the native tests pass; the integration logic is covered by native tests where possible; the README contains the HIL checklist. Hardware verification (AC-004) is reported as BLOCKED_HARDWARE until the user runs it.

## 3. Preconditions

Predecessors: T09 = PASS
Required decisions: D-001..D-020, C-001..C-011 (decision ledger).
Environment: PlatformIO Core 6.x on PATH (`pio`); network access for the first PlatformIO toolchain/library download; Go for `protocol` tests. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `firmware/lib/enviro_node/src/{storage,network,sensors,board}/**`
- `firmware/lib/enviro_node/src/core/**` (only bug fixes needed by the integration, with tests)
- `firmware/devices/drybox/**` (except `secrets.h`, which must never be created)
- `firmware/test/**`
- `firmware/README.md` (new)

New configuration files in this list are authorized under D-020 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger;
- add dependencies other than those named in spec §9 and this task;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. Storage: LittleFS `IKvStore` (ESP8266), NVS `IKvStore` (ESP32).
2. Board shim: watchdog feed, 64-bit uptime, hardware RNG for `boot_id`, free heap, restart; handles the ESP8266 and ESP32 core API differences.
3. Network: non-blocking Wi-Fi → MQTT → online state machine using the core backoff. 256dpi/arduino-mqtt with LWT (status offline, reason `connection lost`, QoS1 retained), keepalive 30 s, timeouts ≤ 3 s. On connect publish metadata, then status online (with a boot-counter reason when applicable), then drain the outbox (≤ 10 per loop, ack on PUBACK). Heartbeat every 60 s, QoS0. Restart after 60 min without a session.
4. NTP: configTime with the configured server; `time_quality` synced only after the first sync.
5. DHT11 driver (Adafruit DHT on D5/GPIO14): read every 60 s via a millis scheduler, retry once after 2.1 s, quality mapping from the core, first reading `uncertain`.
6. `ENVIRO_PLACEHOLDER_CONFIG` → never attempt a connection; log a serial error every 10 s.
7. README: wiring (smart-drybox.md §5), copy `secrets.example.h` to `secrets.h`, `provision-node.sh drybox-001`, flash/monitor commands, and the 10-step hardware checklist from the plan (boot counter monotonic across resets; metadata+online retained first; telemetry every 60 s; API latest shows values; unplug DATA → sensor_error; broker down 10 min → LWT, ordered backfill, no duplicates; AP off/on → reconnect, no WDT reset; power cycle; NTP blocked → unsynced; 24 h free_heap flat).

Invariants: INV-001..INV-007 as applicable. Do not invent missing product semantics; return BLOCKED with evidence. For implementation-internal gaps, choose the simplest option and record it in the report.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned actions UO-01..UO-05 are in spec §17. Report any newly discovered action in the same format.

## 8. Tests

See the RED/GREEN sections below and plan §7.

## 9. Mandatory Verification

### RED
Scenario/method: Native tests first for the extractable integration logic (connect-sequence ordering metadata → status → drain; outbox drain only after ack; placeholder config → no connect attempt; first-reading `uncertain`), observed failing before implementation.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: Those tests green; `pio run -e drybox_esp8266 -e drybox_esp32` succeeds; `pio test -e native` green; README checklist present. HIL: BLOCKED_HARDWARE (user-executed, AC-004).
Actual: PENDING
Status: PENDING

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd firmware && pio run -e drybox_esp8266 -e drybox_esp32 && pio test -e native`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

PENDING
