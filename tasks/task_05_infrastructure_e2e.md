# Task 05 — Infrastructure, scripts and E2E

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
Plan Steps: P05
Requirements: REQ-009, REQ-010
Acceptance Criteria: AC-009, AC-010, AC-011, AC-012

## 1. Dispatch Compliance

Dispatch per decision D-013: direct `codex exec` with explicit `--model` and `model_reasoning_effort` (CCB dispatch.py is not used because its path allowlist rejects required files). The coordinator performs the pre/post git status scope check.

Dispatch Route Status: UNVERIFIABLE
Requested Model: gpt-6.2-sol
Requested Effort: medium
Observed Effective Model: unavailable
Observed Effective Effort: unavailable

## 2. Objective

Create Docker Compose stack, Mosquitto config/ACL, Dockerfiles, `.env.example`, provisioning/backup/restore/security/E2E scripts and the run guide; prove the stack end to end.

Done when: security-test.sh and e2e.sh exit 0; compose build/config gate PASS.

## 3. Preconditions

Predecessors: T02, T03, T04 = PASS
Required decisions: see decision ledger (D-001..D-012, C-001..C-006).
Environment: Go >= 1.23 on PATH; Docker running. Missing toolchain => BLOCKED_ENVIRONMENT.

## 4. Allowed Scope

- `infrastructure/** (new)`
- `backend/Dockerfile, backend/.dockerignore (new)`
- `tools/node-simulator/Dockerfile (new)`
- `.env.example (new; placeholders only)`

New configuration files in this list are authorized under D-002 (create only, no secrets).

## 5. Forbidden Scope

Do not:
- read, search, or modify any pre-existing configuration/environment file, `.env`, or files under `secrets/`;
- modify `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/*.md`, `docs/agents/**`, `.claude/**`, `scripts/ccb/**`, `tasks/**`;
- modify files outside Allowed Scope or change contracts defined in the spec/OpenAPI/schemas;
- add dependencies other than those in D-010 (plus those explicitly named in this task);
- commit, stage, push or alter Git state.

## 6. Executor Contract

1. Compose per REQ-009 (services mosquitto, postgres, migrate, backend, simulator under profile `sim`), named volumes pg_data, mosquitto_data, mosquitto_secrets, backups; networks edge + data(internal).
2. mosquitto.conf per infra proposal: listener 1883, allow_anonymous false, password_file /mosquitto/secrets/passwd, acl_file, max_packet_size 16384, persistence, stdout logs; commented listener 8883 TLS block.
3. ACL: `pattern write env/v1/nodes/%u/{telemetry,status,heartbeat,metadata,config/reported,commands/ack,events}`, `pattern read env/v1/nodes/%u/{config/set,commands}`; user svc-backend read env/v1/nodes/+/#.
4. Bootstrap of svc-backend password into passwd volume from MQTT_BACKEND_PASSWORD (init step/script); provision-node.sh/revoke-node.sh per spec; never echo passwords.
5. Backend Dockerfile multi-stage golang -> gcr.io/distroless/static nonroot, build context repo root (needs protocol module).
6. Scripts bash (Git Bash compatible), `set -euo pipefail`; e2e.sh generates secrets/test.env with random throwaway values, compose up --wait, provision sim-001..003, run simulator 30s, curl latest for each node with token and assert non-empty, docker compose restart then re-assert, backup.sh + test-restore.sh, teardown -v.
7. security-test.sh: anonymous connect refused; sim-001 publish to sim-002 topic not received by svc-backend subscriber within 5s; revoked node cannot reconnect.
8. infrastructure/README.md: prerequisites, .env setup with <SET_BY_USER>, up, provisioning, LAN bind + ufw note, backup/restore, TLS deferred note.

Invariants: INV-001..INV-008 as applicable. Do not invent missing semantics; return BLOCKED with evidence.

## 7. External Configuration / Environment Actions

Planned action: none by agent. User-owned: install Go/Docker; create `.env` from `.env.example` (spec §17).
Discovered additional action during execution: report in the same schema.

## 8. Tests

- See plan §7 (P05).

## 9. Mandatory Verification

### RED
Scenario/method: Run security-test.sh against stack: anonymous and cross-node publish must be rejected (RED-009). Before ACL is written, cross-node test must be observed failing.
Actual: PENDING
Status: PENDING

### GREEN
Scenario/method: `bash infrastructure/scripts/e2e.sh` exit 0 (GREEN-006) incl. restart persistence and restore check.
Actual: PENDING
Status: PENDING

Verification ceiling: V3

### Task Buildability Gate

Required: YES
Exact build command: `docker compose -f infrastructure/docker-compose.yml --env-file secrets/test.env config -q && docker compose -f infrastructure/docker-compose.yml --env-file secrets/test.env build`
Result: PENDING

## 10. Stop Conditions

Return BLOCKED when repository evidence contradicts the contract, a decision is missing, scope must be exceeded, or toolchain is unavailable (BLOCKED_ENVIRONMENT).

## 11. Coordinator Audit

Attempts: 1 (executor BLOCKED_ENVIRONMENT only on `bash -n`, which the sandbox could not run; coordinator ran it: all 7 scripts OK).
Scope: PASS — 16 files: infrastructure/**, backend/Dockerfile, backend/.dockerignore, tools/node-simulator/Dockerfile, .env.example (placeholders only). No .env or secrets/ created by the executor.
RED-009 (coordinator-run, outside sandbox): `bash infrastructure/scripts/security-test.sh` exit 0 — own-topic positive control delivered; anonymous refused (CONNACK checked); sim-001 -> sim-002 telemetry not delivered; sim-001 cannot read another node's commands (with positive control); revoked sim-002 refused.
GREEN-006 (coordinator-run): `bash infrastructure/scripts/e2e.sh` exit 0 — 3 simulated nodes -> latest non-empty for each via authenticated API; after restart of postgres/mosquitto/backend latest still present; backup + test-restore verified counts.
AC-009..AC-012: PASS. Secret scan of new files: no hard-coded secrets; `secrets/` is gitignored (test env + node creds generated at runtime).
Buildability: PASS — `docker compose ... config -q` and image builds succeeded during the runs.
Dispatch route compliance: UNVERIFIABLE (explicit gpt-6.2-sol/medium, D-013). Parent route inheritance: NO.
Verdict: PASS

## 12. Coordinator Clarifications (pre-dispatch; precedence: decision ledger > spec > this section > task body > plan)

Verification split (sandbox has no Docker access): you write all files and run static checks only (`bash -n` on every script; `go build ./...` is unaffected). Do NOT try to run docker. Report `red`/`green`/`buildability` as `NOT_RUN` with evidence "coordinator-run: sandbox has no Docker", status COMPLETED if static checks pass. The coordinator runs compose config/build, `security-test.sh` (RED-009) and `e2e.sh` (GREEN-006) outside the sandbox; failures come back as remediation.

Additional allowed path: `infrastructure/scripts/lib.sh` (shared helpers). Root `.env.example` (placeholders only).

Compose (`infrastructure/docker-compose.yml`, project name `envirohub`):
- `.env` keys (repo root, passed with `--env-file`): `POSTGRES_PASSWORD`, `MQTT_BACKEND_PASSWORD`, `API_TOKEN`, `MQTT_BIND_ADDR` (default 127.0.0.1), `LOG_LEVEL` (default info). Passwords must be URL-safe (document it; e2e generates hex).
- `mosquitto-init` (one-shot, image eclipse-mosquitto:2.0): ensure `/mosquitto/secrets/passwd` exists in volume `mosquitto_secrets`, (re)set `svc-backend` password from `MQTT_BACKEND_PASSWORD` via `mosquitto_passwd -b`, fix ownership/mode for the mosquitto user (0700 file perms requirement of Mosquitto 2). `mosquitto` depends on it `service_completed_successfully`.
- `mosquitto`: config + acl bind-mounted read-only from `infrastructure/mosquitto/`; healthcheck of your choice that works in the image (e.g. busybox `nc -z localhost 1883` if available).
- `postgres`: postgres:17-alpine, `POSTGRES_USER=envirohub`, `POSTGRES_DB=envirohub`, no host port, network `data` (internal), healthcheck pg_isready, volume `pg_data`.
- `migrate`: backend image, command `migrate up`, depends on healthy postgres.
- `backend`: build context repo root (`..` relative to compose file), Dockerfile `backend/Dockerfile`; env `DATABASE_URL=postgres://envirohub:${POSTGRES_PASSWORD}@postgres:5432/envirohub?sslmode=disable`, `MQTT_URL=tcp://mosquitto:1883`, `MQTT_USERNAME=svc-backend`, `MQTT_PASSWORD=${MQTT_BACKEND_PASSWORD}`, `API_TOKEN`, `HTTP_ADDR=:8080`; port `127.0.0.1:8080:8080`; healthcheck `wget -qO- http://127.0.0.1:8080/healthz`.
- C-011: backend runtime image is `alpine:3` with a non-root user (not distroless) so the healthcheck can use busybox wget; binary at `/app/server`, entrypoint `/app/server`, default cmd `serve`.
- `simulator` (profile `sim`): image from `tools/node-simulator/Dockerfile` (build context repo root), network `edge`, bind mount `../secrets/nodes:/creds:ro`, broker `tcp://mosquitto:1883`.
- networks `edge`, `data` (`internal: true`); volumes `pg_data`, `mosquitto_data`, `mosquitto_secrets`, `backups`; restart `unless-stopped` for long-running services.
- `infrastructure/compose.test.yml` overlay is optional; use it only if needed (e.g. to mount a backups dir).

Scripts (bash, Git Bash + Linux compatible): start with `set -euo pipefail` and `export MSYS_NO_PATHCONV=1`; resolve repo root from script location; never echo passwords/tokens; use `docker compose -p envirohub -f infrastructure/docker-compose.yml --env-file "$ENV_FILE"` (ENV_FILE defaults to repo-root `.env`; tests use `secrets/test.env`).
- `provision-node.sh <node_id>`: validate id (`^[a-z0-9][a-z0-9-]{2,62}$`, not `svc-`), random hex password (`openssl rand -hex 24` or /dev/urandom), `mosquitto_passwd -b` inside the mosquitto container, `kill -s HUP` mosquitto, `exec -T backend /app/server node add <id>` (treat "already exists" as error), write `secrets/nodes/<id>.env` with `MQTT_USERNAME`/`MQTT_PASSWORD` (chmod 600).
- `revoke-node.sh <node_id>`: `mosquitto_passwd -D`, HUP, `/app/server node disable <id>`, delete the credential file.
- `backup.sh`: `pg_dump -Fc` inside the postgres container to `/backups/envirohub-<UTC timestamp>.dump` in the `backups` volume (mount the volume into postgres); prints the dump filename.
- `test-restore.sh [dump]`: latest dump by default; create `envirohub_restore_check`, `pg_restore --no-owner --exit-on-error`, compare row counts of nodes, sensors, measurements, latest_measurements and `max(received_at)` of measurements vs source, drop scratch DB; non-zero exit on mismatch.
- `security-test.sh` (self-contained: generate `secrets/test.env` with random hex values if missing, `up -d --build --wait`, provision sim-001 and sim-002, teardown `down -v` via trap unless `KEEP_STACK=1`): (1) positive control: sim-001 publishes to its own telemetry topic and a `svc-backend` mosquitto_sub receives it; (2) anonymous publish fails; (3) sim-001 publishing to `env/v1/nodes/sim-002/telemetry` is NOT received by a svc-backend subscriber within 5 s; (4) sim-001 cannot receive sim-002's `commands` topic; (5) after `revoke-node.sh sim-002`, sim-002 connect fails. Use mosquitto_pub/sub inside the mosquitto container.
- `e2e.sh` (self-contained, same setup/teardown): provision sim-001..003, run simulator container for 30 s with `--nodes 3 --prefix sim- --interval 2s --cred-dir /creds`, then for each node assert `GET /api/v1/devices/<id>/latest` (Bearer from test env) returns ≥1 item; `docker compose restart`, wait for backend health, re-assert; run backup.sh then test-restore.sh; exit 0 only if all pass.
- `infrastructure/README.md`: prerequisites, `.env` setup with `<SET_BY_USER>`, up/down, provisioning/revocation, simulator, LAN bind + ufw example, backup/restore, TLS deferred (D-009), running the tests.
- Executor discretion for implementation-internal gaps: choose the simplest option and record it in a report check instead of BLOCKED.
