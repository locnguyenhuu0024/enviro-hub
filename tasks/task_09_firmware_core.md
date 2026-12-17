# Task 09 — Firmware core library, native tests and protocol goldens

Status: PASS
Agent Role: implementation_executor
Executor Class: E3
Target Model: gpt-6.2-sol
Target Effort: medium
Target Route: gpt-6.2-sol / medium
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md`
Plan Steps: P09
Requirements: REQ-001, REQ-002, REQ-003, REQ-004 (pure logic)
Acceptance Criteria: AC-001, AC-002, AC-003

## 1. Dispatch Compliance

Dispatch per decision D-019: direct `codex exec` with explicit `--model gpt-6.2-sol` and `-c model_reasoning_effort=medium`. The coordinator performs the pre/post `git status` scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: unavailable
Observed Effective Effort: unavailable

## 2. Objective

Create the PlatformIO project skeleton (three envs) and the pure C++ core with native unit tests, plus firmware golden fixtures validated by the protocol schema tests.

Done when: RED-001/RED-002 then GREEN-001/GREEN-002 proven for the core; both board builds pass with a compiling stub `main.cpp`; build gate PASS.

## 3. Preconditions

Predecessors: none
Required decisions: D-001..D-020, C-001..C-011 (decision ledger).
Environment: PlatformIO Core 6.x on PATH (`pio`); network access for the first PlatformIO toolchain/library download; Go for `protocol` tests. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `firmware/platformio.ini` (new; envs `drybox_esp8266` board `nodemcuv2` + LittleFS, `drybox_esp32` board `esp32dev`, `native`; platforms and `lib_deps` pinned to exact versions)
- `firmware/.gitignore` (new; must ignore `.pio/` and `devices/drybox/include/secrets.h`)
- `firmware/lib/enviro_node/src/core/**`, `firmware/lib/enviro_node/src/sensors/isensor.h`, `firmware/lib/enviro_node/src/storage/ikv_store.h`
- `firmware/devices/drybox/src/main.cpp` (stub that compiles on both boards), `firmware/devices/drybox/include/node_config.h`, `firmware/devices/drybox/include/secrets.example.h` (placeholders `<SET_BY_USER>` only)
- `firmware/test/**`
- `protocol/fixtures/valid/telemetry__fw-dht11-good.json`, `telemetry__fw-dht11-sensor-error.json`, `telemetry__fw-dht11-unsynced.json`, `telemetry__fw-dht11-out-of-range.json`, `heartbeat__fw-dht11.json`, `metadata__fw-dht11.json`, `status__fw-online.json`, `status__fw-lwt.json` (new)

New configuration files in this list are authorized under D-020 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file (`.env*`, `infrastructure/docker-compose.yml`, `infrastructure/compose.test.yml`, `backend/Dockerfile`, root `.gitignore`, `go.work`, `infrastructure/mosquitto/**`), or anything under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope, or change contracts fixed by the spec, OpenAPI, schemas or decision ledger;
- add dependencies other than those named in spec §9 and this task;
- print, log or commit any secret; commit, stage, push or otherwise alter Git state.

## 6. Executor Contract

1. Core modules are pure C++ (no Arduino headers), so they compile for `native`: `payload` (ArduinoJson 7 serializers for telemetry, heartbeat, status, metadata per REQ-002), `quality` (C-002 mapping), `backoff` (full jitter, 1 s base, 60 s cap, overflow-safe), `outbox` (ring of 360 compact samples, drop-oldest with a counter, peek/ack FIFO), `boot_counter` (A/B records with CRC32 over `IKvStore`, per REQ-003 including the reset and unpersisted reasons), `timefmt` (UTC `YYYY-MM-DDTHH:MM:SSZ`), `config_check` (placeholder detection), `uptime` (64-bit to uint32 seconds clamp), `rssi` (omit outside -127..0).
2. `ISensor` returns readings `{type, unit, value(optional), quality}`; the serializer never depends on a driver type.
3. `node_config.h` uses `__has_include("secrets.h")` and falls back to `secrets.example.h`, defining `ENVIRO_PLACEHOLDER_CONFIG`.
4. Goldens: deterministic inputs serialized by the core must equal the fixture files (compare canonical JSON). The native tests read the fixtures via a build flag path to `../protocol/fixtures/valid`, and check each `(type, unit)` against `protocol/metric_types.json`.
5. Values rounded to 1 decimal; payload ≤ 1 KiB enforced (serializer error otherwise).

Invariants: INV-001..INV-007 as applicable. Do not invent missing product semantics; return BLOCKED with evidence. For implementation-internal gaps, choose the simplest option and record it in the report.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned actions UO-01..UO-05 are in spec §17. Report any newly discovered action in the same format.

## 8. Tests

See the RED/GREEN sections below and plan §7.

## 9. Mandatory Verification

### RED
Scenario/method: Write the native tests first and observe them fail: NaN reading serialized as 0 or NaN; unsynced telemetry containing a `timestamp` key; rssi 31 emitted; uptime past 2^32 ms wrong; boot counter after an injected write fault or a corrupt slot ≤ the previous one; outbox dropping an un-acked sample or breaking FIFO; backoff above its cap or overflowing at large attempts; quality boundaries 19.9/20/90/90.1 and the 0&0 case wrong; one deliberately mutated golden copy must fail the comparison.
Actual: 13 native assertion failures before implementation; golden/recovery mutations fail at the formal checkpoint.
Status: PASS

### GREEN
Scenario/method: `cd firmware && pio test -e native` all green; `cd protocol && go test ./...` green with the new fixtures; `cd firmware && pio run -e drybox_esp8266 -e drybox_esp32` succeeds without `secrets.h`.
Actual: pio test -e native 15/15; protocol go test ok; both board builds ok (coordinator rerun).
Status: PASS

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd firmware && pio run -e drybox_esp8266 -e drybox_esp32 && pio test -e native`
Result: PASS — cd firmware && pio run -e drybox_esp8266 -e drybox_esp32 && pio test -e native exit 0 (coordinator rerun)

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, the scope must be exceeded, or the toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Attempts: 3 (a1–a2 BLOCKED on a real REQ-003 defect, a3 COMPLETED)
Scope: PASS — `firmware/**` (new) and 8 new `protocol/fixtures/valid/*__fw-*.json`. Config files created under D-020: `firmware/platformio.ini`, `firmware/.gitignore` (contents not inspected; behaviour verified: `git check-ignore` ignores `devices/drybox/include/secrets.h` and `.pio/`), `secrets.example.h` (placeholders only). Stray `go.work.sum` removed.
Acceptance: AC-001 PASS (both board builds without secrets.h; native tests). AC-002 PASS (goldens validated by `protocol` schema tests; serializer compared byte-for-byte in native tests). AC-003 PASS (boot counter per REQ-003 r2 incl. repeated-corruption counterexample, outbox, backoff, quality boundaries, rssi/uptime clamps).
Contract change: REQ-003 revised to r2 / C-012 after attempts 1–2 found the r1 recovery rule could repeat a counter (valid executor findings).
Code review: boot_counter.cpp matches r2 (+2 and write-both on a present-invalid slot; preserves the only valid record until the peer verifies; saturating add; unpersisted fallback).
RED evidence: executor observed 13 assertion failures before implementation and mutation failures at the formal checkpoint.
GREEN evidence: coordinator rerun `pio run -e drybox_esp8266 -e drybox_esp32` (2 succeeded), `pio test -e native` (15/15), `cd protocol && go test ./...` ok.
Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/medium). Route assessment: FIT.
Task buildability gate: PASS — coordinator rerun of the exact gate command.
Verdict: PASS

## 12. Coordinator Clarifications (attempt 2; precedence: decision ledger > spec > this section > task body)

- CL-T09-1 (answers attempt-1 BLOCKED, refines REQ-003; gaps in `boot_counter` are allowed, only strict increase matters):
  - Both slots valid → `next = max + 1`.
  - Exactly one slot valid **and the other slot's file/key exists but is invalid** (torn write or corruption; we cannot know whether the invalid one was newer) → `next = valid + 2`. This is strictly greater than any counter previously issued from either slot, whichever one was corrupted.
  - Exactly one slot valid and the other is absent (first boots) → `next = valid + 1`.
  - No slot valid: if no slot files/keys exist → 1 (first boot); if slots exist but none is valid, or the filesystem had to be formatted → 1 with `reason: "boot_counter_reset"` (operator runs `reset-epoch`; documented).
  - Write still fails after 3 retries → RAM `max_known + 2` with `reason: "boot_counter_unpersisted"`. Strict increase across a later reboot is **not** guaranteed in this case; it is a documented, reported exception and is excluded from RED-002.
  - Saturate at 2^32−1 in every branch.
  - RED-002/GREEN-002 scenarios: (a) power cut during the write of the target slot (torn record) → next boot strictly greater; (b) the newest committed slot corrupted afterwards → next boot strictly greater; (c) both corrupt → 1 + reset reason; (d) persistent write failure → unpersisted reason (no strictness assertion across reboot).
- CL-T09-2 (supersedes CL-T09-1; answers attempt-2 BLOCKED): spec REQ-003 has been revised (spec r2, C-012). Implement REQ-003 r2 exactly: on an invalid-but-present slot issue `valid + 2` and write it to BOTH slots (invalid slot first); both valid → `max + 1` to the smaller slot. RED-002/GREEN-002 must include: (a) torn write of the target slot → next boot strictly greater than every issued counter; (b) newest committed slot corrupted → strictly greater; (c) repeated corruption of the slot just written across several boots (the attempt-2 counterexample: A=1, B invalid → issue 3 to both; corrupt B → must issue 5, not 3) → strictly increasing every time; (d) both corrupt → 1 + reset reason; (e) persistent write failure → unpersisted reason, no cross-reboot strictness assertion.
