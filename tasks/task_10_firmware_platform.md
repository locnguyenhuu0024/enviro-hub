# Task 10 — Firmware platform layer, drybox app and hardware checklist

Status: PASS (AC-004 BLOCKED_HARDWARE, user-executed)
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

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: high
Observed Effective Model: UNVERIFIABLE
Observed Effective Effort: UNVERIFIABLE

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
Actual: Attempt 2 (CL-T10-3): `pio test -e native --without-testing` built, `.pio/build/native/program.exe` exited 5 — 20 tests, 5 failures (announcement order, PUBACK retention, placeholder behaviour, restart timing, sensor sampling); the 15 T09 tests passed.
Status: PASS

### GREEN
Scenario/method: Those tests green; `pio run -e drybox_esp8266 -e drybox_esp32` succeeds; `pio test -e native` green; README checklist present. HIL: BLOCKED_HARDWARE (user-executed, AC-004).
Actual: Executor: same commands exit 0, 20/20. Coordinator rerun outside the sandbox: `pio test -e native` 20/20 PASSED; `pio run -e drybox_esp8266 -e drybox_esp32` both SUCCESS without `secrets.h` (ESP8266 RAM 47.7 % / flash 31.5 %, ESP32 RAM 16.5 % / flash 60.6 %); `cd protocol && go test ./...` ok. README hardware checklist present (10 steps). HIL: BLOCKED_HARDWARE (AC-004, user-executed).
Status: PASS

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd firmware && pio run -e drybox_esp8266 -e drybox_esp32 && pio test -e native`
Result: PASS (coordinator rerun, exit 0)

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Owning checkout: `D:\working\Ca Nhan\enviro-hub` @ `feature/phase2-first-node`, base HEAD `fd1747c`. Toolchain installed with user approval on 2026-12-18: PlatformIO Core 6.2.0 (pip), MinGW-w64 gcc 16.2 (winget WinLibs UCRT).
Attempts: 2. a1 BLOCKED_ENVIRONMENT (sandbox cannot open the PlatformIO output named pipe; CL-T10-1 fixture fix applied and kept). a2 COMPLETED after CL-T10-3.
Pre-existing defect found at baseline: T09 `FIXTURE_DIR` expanded with Windows backslashes (escape sequences), so two golden tests could not open fixtures on Windows; fixed in-scope in `firmware/test/test_core/test_core.cpp` (FIXTURE_DIR first, `__FILE__`-relative fallback). `platformio.ini` unchanged.
Scope: PASS — changed paths: `firmware/README.md`, `firmware/devices/drybox/src/main.cpp`, `firmware/lib/enviro_node/src/{board,network,sensors,storage}/**`, `firmware/test/test_core/test_core.cpp`. No `secrets.h`, no core change, no new library, no protected file.
Acceptance: AC-001 PASS (both board builds and native suite; placeholder config builds and never connects). AC-004 BLOCKED_HARDWARE (10-step checklist in `firmware/README.md`; requires UO-05 and the physical node).
Code review: LittleFS (ESP8266) / NVS (ESP32) boot store; 256dpi MQTT with retained QoS1 LWT, keepalive 30 s, 3 s TCP and command timeouts; connect sequence metadata → status online (boot-counter reason once) → outbox drain with ack only after PUBACK (one QoS1 publish per loop tick, within the ≤ 10 bound); heartbeat QoS0 every 60 s; restart after 60 min without a session; DHT11 read every 60 s with one 2.1 s retry, first reading `uncertain`; placeholder logs every 10 s.
Executor choices accepted: one outbox sample per tick; Wi-Fi attempt timeout 15 s before backoff; broker address as LAN IPv4 per UO-05.
Task buildability gate: PASS. Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/high, D-019). Parent route inheritance: NO. Route assessment: FIT (a1 was environment, not capability).
Verdict: PASS

## 12. Coordinator Clarifications (pre-dispatch, 2026-12-18; precedence: decision ledger > spec > this section > task body)

- CL-T10-1 (environment portability, observed by the coordinator on the Windows owning checkout): `pio test -e native` fails at baseline because `platformio.ini` defines `-DFIXTURE_DIR="${PROJECT_DIR}/../protocol/fixtures/valid"`, and `${PROJECT_DIR}` expands with backslashes (`D:\working\Ca Nhan\...`), which the compiler treats as escape sequences, so `telemetryGoldens`/`otherGoldens` cannot open the fixtures. `platformio.ini` stays out of scope. Fix it inside `firmware/test/**` only: open fixtures through a helper that tries `FIXTURE_DIR` first and, if that fails, resolves `protocol/fixtures/valid` relative to the test source (`__FILE__`, resolved against the current directory when relative). Golden semantics must not change; fixtures are CRLF in this checkout (`core.autocrlf=true`), so comparisons must stay parse-based. The native suite must pass on Windows (MinGW-w64 gcc 16.2) and remain portable to macOS/Linux.
- CL-T10-2 (environment): PlatformIO Core 6.2.0 and MinGW-w64 gcc are installed; both ESP toolchains are present after the coordinator's baseline build. The executor sandbox cannot reach Docker (not needed for this task).
- CL-T10-3 (answers attempt-1 BLOCKED_ENVIRONMENT): inside the executor sandbox `pio test -e native` cannot open the Windows named pipe PlatformIO uses for output capture (WinError 5). The coordinator verified outside the sandbox that `pio test -e native` passes 15/15 with the attempt-1 CL-T10-1 fix. For RED/GREEN inside the sandbox, build with `pio test -e native --without-testing` and run `.pio/build/native/program.exe` directly; record its Unity summary as evidence. Do not return BLOCKED for the named-pipe limitation. The coordinator reruns the real `pio test -e native` during audit.
