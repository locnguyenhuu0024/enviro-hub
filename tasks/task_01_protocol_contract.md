# Task 01 — Protocol contract and workspace

Status: PASS
Agent Role: implementation_executor
Executor Class: E2
Target Model: gpt-6.2-sol
Target Effort: low
Target Route: gpt-6.2-sol / low
Route Binding: EXPLICIT
Parent Route Inheritance: FORBIDDEN
Specification: `docs/agents/specs/2026-12-17-phase1-foundation-design.md`
Plan: `docs/agents/plans/2026-12-17-phase1-foundation.md`
Plan Steps: P01
Requirements: REQ-001
Acceptance Criteria: AC-001

## 1. Dispatch Compliance

Dispatch per decision D-013: direct `codex exec` with explicit `--model` and `model_reasoning_effort` (CCB dispatch.py is not used because its path allowlist rejects required files). The coordinator performs the pre/post git status scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: low
Observed Effective Model: unavailable
Observed Effective Effort: unavailable

## 2. Objective

Create ADRs, MQTT JSON Schemas v1, metric registry, topic doc, OpenAPI 3.1, golden fixtures and the `protocol` Go module with an embedded validator; create `go.work`, `.gitignore`, `.gitattributes`.

Done when: `cd protocol && go test ./...` passes with every valid fixture accepted and every invalid fixture rejected; build gate PASS.

## 3. Preconditions

Predecessors: none
Required decisions: see decision ledger (D-001..D-012, C-001..C-006).
Environment: Go >= 1.23 on PATH. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `docs/adr/** (new)`
- `protocol/** (new; includes protocol/go.mod, protocol/go.sum)`
- `go.work (new; `use ./protocol` now — later tasks append their module with `go work use`)`
- `.gitignore (new; rules per REQ-010)`
- `.gitattributes (new; LF for *.sh *.conf acl *.sql)`

New configuration files in this list are authorized under D-002 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file, `.env`, or files under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope or change contracts defined in the spec/OpenAPI/schemas;
- add dependencies other than those in D-010 (plus those explicitly named in this task);
- commit, stage, push or alter Git state.

## 6. Executor Contract

1. Write ADRs 0001-0008 covering D-005..D-012 and C-001..C-006 (Context/Decision/Consequences, English).
2. Write schemas `protocol/schemas/{telemetry,heartbeat,status,metadata}.v1.json` (draft 2020-12) exactly per spec REQ-001 and spec Appendix A (exhaustive field/QoS contract, C-008), including the timestamp iff synced rule (if/then/else) and `svc-` prefix exclusion on node_id.
3. Write `protocol/metric_types.json` from architecture §3 with C-001 units and data_type; include `rssi`(dBm), `uptime`(s), `free_heap`(By).
4. Write `protocol/mqtt-topics.md` (topics, QoS, retain, ACL summary, semantic rules not expressible in schema: registry/unit/type/duplicate-pair/NaN/future-timestamp/size).
5. Write `protocol/openapi.yaml` (OpenAPI 3.1) per REQ-007 including the exact wire format (C-007) and bearerAuth security scheme.
6. Fixtures: >=1 valid per kind incl. drybox-001 example; invalid fixtures one-reason-each named `<kind>__<reason>.json` covering every schema-expressible REQ-001 rule.
7. `protocol.go`: `//go:embed schemas/*.json metric_types.json`; `Validate(kind string, payload []byte) error`, `MetricTypes() ([]MetricType, error)`; compile schemas once (santhosh-tekuri/jsonschema/v6). Module path `github.com/locnguyenhuu0024/enviro-hub/protocol`.
8. Tests: table-driven over fixtures dirs.
9. Exact Go API (authoritative for T01; plan P01 matches): package `protocol`; `const (KindTelemetry = "telemetry"; KindHeartbeat = "heartbeat"; KindStatus = "status"; KindMetadata = "metadata")`; `func Validate(kind string, payload []byte) error` (unknown kind -> non-nil error; JSON-schema validation only, semantic registry/unit/NaN/future-timestamp/size checks are T02's); `type MetricType struct { Key string `+"`json:\"key\"`"+`; DisplayName string `+"`json:\"display_name\"`"+`; CanonicalUnit string `+"`json:\"canonical_unit\"`"+`; DataType string `+"`json:\"data_type\"`"+` /* numeric|boolean|text */; MinValue *float64 `+"`json:\"min_value\"`"+`; MaxValue *float64 `+"`json:\"max_value\"`"+` }`; `func MetricTypes() ([]MetricType, error)` returning the embedded `metric_types.json` (a JSON array of these objects) in file order.
10. Fixture naming: `protocol/fixtures/valid/<kind>__<name>.json` and `protocol/fixtures/invalid/<kind>__<reason>.json`; the test derives the kind from the prefix before `__`.
11. Where this task and the plan/spec differ, the order of precedence is: decision ledger > spec > this task > plan; report any remaining contradiction in the report's checks but proceed if precedence resolves it.

Invariants: INV-001..INV-008 as applicable. Do not invent missing semantics; return BLOCKED with evidence.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned: install Go/Docker; create `.env` from `.env.example` (spec §17).
Discovered additional action during execution: report in the same schema.

## 8. Tests

- See plan §7 (P01).

## 9. Mandatory Verification

### RED
Scenario/method: Stub `Validate` returning nil; run `go test ./... -run TestInvalidFixtures`; expected FAIL listing invalid fixtures. Then implement.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: `cd protocol && go test ./...`; expected PASS (all valid accepted, all invalid rejected).
Actual: PENDING
Status: PENDING

Verification ceiling: V2

### Task Buildability Gate

Required: YES
Exact build command: `cd protocol && go build ./... && go vet ./...`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, scope must be exceeded, or toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Attempts: 5 (1-3 BLOCKED on contract gaps -> C-007/C-008/signature alignment; 4 BLOCKED_ENVIRONMENT Go cache; 5 COMPLETED).
Scope: PASS — changed paths limited to .gitattributes, .gitignore, go.work, docs/adr/0001-0008, protocol/** (193 files).
Acceptance criteria: AC-001 PASS — 7 valid fixtures accepted, 164 invalid rejected.
Test quality: PASS — table-driven over all fixtures; one rule per invalid fixture; validator uses real embedded schemas with format assertion.
RED evidence: executor observed stub failing TestInvalidFixtures (exit 1).
GREEN evidence: coordinator rerun `cd protocol && go test -count=1 ./...` -> ok.
RED-before-GREEN: PASS (executor report order).
Architecture/contract conformance: PASS — schemas match Appendix A; OpenAPI has bearerAuth, problem+json, next_cursor envelopes; Go API matches task item 9.
Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/low via codex exec, D-013).
Parent route inheritance: NO
Task buildability gate: PASS — coordinator rerun `cd protocol && go build ./... && go vet ./...` exit 0.
Verdict: PASS
