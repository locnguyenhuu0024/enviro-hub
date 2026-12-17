# Task 04 — Node simulator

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
Plan Steps: P04
Requirements: REQ-008
Acceptance Criteria: AC-008

## 1. Dispatch Compliance

Dispatch per decision D-013: direct `codex exec` with explicit `--model` and `model_reasoning_effort` (CCB dispatch.py is not used because its path allowlist rejects required files). The coordinator performs the pre/post git status scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: unavailable
Observed Effective Effort: unavailable

## 2. Objective

Implement the Go node simulator CLI with all REQ-008 scenarios and payload tests against protocol schemas.

Done when: Scenario generator tests pass; build gate PASS.

## 3. Preconditions

Predecessors: T01 = PASS (logically independent of T02/T03; serialized by transport)
Required decisions: see decision ledger (D-001..D-012, C-001..C-006).
Environment: Go >= 1.23 on PATH. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `tools/node-simulator/** (new) except Dockerfile`
- `go.work (only via `go work use ./tools/node-simulator`)`

New configuration files in this list are authorized under D-002 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file, `.env`, or files under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope or change contracts defined in the spec/OpenAPI/schemas;
- add dependencies other than those in D-010 (plus those explicitly named in this task);
- commit, stage, push or alter Git state.

## 6. Executor Contract

1. Module `github.com/locnguyenhuu0024/enviro-hub/tools/node-simulator`; may import protocol module; MUST NOT import backend/internal.
2. Pure generator: Generate(scenario, nodeState, rng, now) []Publish{Topic, Payload, QoS, Retain}; seeded math/rand/v2.
3. Scenarios per REQ-008; `reboot` increments boot_counter and resets sequence; `boot_regression` decrements boot_counter; `unsynced_clock` omits timestamp; `oversize` > 8 KiB; `burst_replay` replays buffered older sequences.
4. Publisher: paho, per-node credentials from --cred-dir/<node_id>.env (MQTT_USERNAME, MQTT_PASSWORD), LWT status offline retained, metadata+status online retained on connect, telemetry QoS1 not retained, heartbeat every interval.
5. Graceful shutdown on --duration or SIGINT.

Invariants: INV-001..INV-008 as applicable. Do not invent missing semantics; return BLOCKED with evidence.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned: install Go/Docker; create `.env` from `.env.example` (spec §17).
Discovered additional action during execution: report in the same schema.

## 8. Tests

- See plan §7 (P04).

## 9. Mandatory Verification

### RED
Scenario/method: Tests: payloads from the malformed, oversize and topic_mismatch scenarios must FAIL protocol.Validate or size/topic check (RED-008); observe test failing before generator implemented.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: normal, duplicate, out_of_order, reboot, unsynced_clock, sensor_error, burst_replay, boot_regression payloads all validate (GREEN-005). `cd tools/node-simulator && go test ./...`.
Actual: PENDING
Status: PENDING

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd tools/node-simulator && go build ./... && go vet ./...`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, scope must be exceeded, or toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Attempts: 2 (1 BLOCKED on undefined reboot trigger -> `--trigger-after`; 2 COMPLETED).
Scope: PASS — tools/node-simulator/{main,generator,publisher,generator_test}.go, go.mod, go.sum; go.work gained `./tools/node-simulator`. No backend/internal import.
Acceptance criteria: AC-008 PASS — invalid scenarios (malformed, oversize >8192 B, topic_mismatch) rejected; 8 valid scenarios validate against protocol schemas.
Code review: generator pure and seeded; QoS/retain per Appendix A; LWT offline retained; per-node credentials, password never logged; reboot/regression trigger once.
RED evidence: executor observed placeholder failing 3 assertions before implementation.
GREEN evidence: coordinator rerun `go test -count=1 ./...` -> ok.
Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/medium, D-013). Parent route inheritance: NO.
Task buildability gate: PASS — coordinator rerun `cd tools/node-simulator && go build ./... && go vet ./...` exit 0.
Live broker behaviour: deferred to T05 by contract.
Verdict: PASS

## 12. Coordinator Clarifications (pre-dispatch, precedence: decision ledger > spec > this section > task body > plan)

- Payload shapes, QoS and retain flags: spec Appendix A exactly. Telemetry QoS1 not retained; heartbeat QoS0; status/metadata QoS1 retained; LWT `{"schema_version":1,"node_id":...,"state":"offline"}` QoS1 retained.
- Topic: `env/v1/nodes/<node_id>/<kind>`. `topic_mismatch` publishes a valid payload of node A to node B's topic (the test asserts topic node_id != payload node_id).
- Node identity: node ids `<prefix><NNN>` zero-padded 3 digits starting at 001 (e.g. `sim-001`). `boot_id` random 8 alphanumerics per boot; `boot_counter` starts at 1; `sequence` starts at 0 per boot and increments per telemetry message.
- Metrics: `--metrics` keys must exist in `protocol.MetricTypes()` (else exit with error); unit = registry canonical unit; values: numeric random walk within [min_value,max_value] when set, else [0,100]; boolean random. One sensor per node: sensor_id `sim_sensor`, driver `sim`. Health: rssi −40..−90, uptime_sec, free_heap.
- time_quality `synced` with RFC3339 UTC `Z` timestamp, except scenario `unsynced_clock`.
- Scenario semantics: normal (valid stream); duplicate (each telemetry published twice identically); out_of_order (every 5th message delayed and sent after the next one); reboot (after `--trigger-after` telemetry messages per node, default 10: new boot_id, boot_counter+1, sequence 0; triggers once); unsynced_clock; sensor_error (every 3rd message one metric quality=sensor_error value=null); malformed (payload is invalid JSON or missing required field); oversize (well-formed JSON whose total size exceeds 8192 bytes; it may be schema-invalid, e.g. many metrics with long string values); topic_mismatch; burst_replay (buffer 10 messages, then publish them all at once in order); boot_regression (after `--trigger-after` telemetry messages per node: boot_counter−1 (initial boot_counter is 2 in this scenario, so it becomes 1), new boot_id, sequence 0; triggers once).
- Tests run without a broker: generator is pure; publisher is not unit-tested against a real broker in T04 (system test in T05).
- Credential file format: lines `KEY=VALUE`, keys `MQTT_USERNAME`, `MQTT_PASSWORD`; ignore blank lines and `#` comments. Never log passwords.
- CLI output: structured slog to stderr; exit code 0 on normal completion, 1 on configuration error.
- Executor discretion: package layout, flag defaults not listed (defaults: --broker tcp://127.0.0.1:1883, --nodes 1, --prefix sim-, --interval 10s, --metrics temperature,humidity, --seed 1, --duration 0 = until SIGINT, --scenario normal).
- Go caches: use the provided GOCACHE/GOMODCACHE/GOPATH; set GOTMPDIR to a directory under GOPATH's parent if the default temp dir is unwritable.
- Add flag `--trigger-after` (int, default 10) used only by reboot and boot_regression.
- Simulator-internal details not specified here (cadences, RNG use, message ordering within a tick, log fields) are executor discretion: choose the simplest option, record it in a report check, and continue rather than returning BLOCKED. BLOCKED remains required only for contradictions with protocol/spec semantics.
