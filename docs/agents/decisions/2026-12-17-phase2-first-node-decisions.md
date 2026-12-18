# Decisions: Phase 2 — First node and UI

Status: ACTIVE
Specification: `docs/agents/specs/2026-12-17-phase2-first-node-design.md`
Plan: `docs/agents/plans/2026-12-17-phase2-first-node.md`

IDs in this ledger are scoped to Phase 2. Phase 1 decisions are cited as `P1/D-xxx` (see `docs/agents/decisions/2026-12-17-phase1-foundation-decisions.md`) and remain in force unless superseded here.

## User Decisions

### D-001 — Scope
Decision: One Tier-L plan for roadmap Phase 2: ESP8266 firmware, backend realtime + alert rules + Telegram, and the Flutter app (dashboard, device detail, history, alert center, rule management, settings).
Impacts: all REQ, T06–T13.

### D-002 — Owning branch
Decision: The user asked the coordinator to merge Phase 1. Done as a local fast-forward of `main` to `8b794af` (not pushed). The owning checkout is `/Users/locnguyen/projects/enviro-hub` on branch `feature/phase2-first-node`, base `8b794af`. No commit or push is authorized.

### D-003 — Hardware
Decision: Only NodeMCU ESP8266 + DHT11 are available. Firmware implements the DHT11 driver only, behind a sensor interface so AHT20/SHT drivers can be added without changing core code. The ESP32 target is build-only (no hardware claim).
Impacts: REQ-001..004.

### D-004 — Notification channels
Decision: In-app (Alert Center + realtime) and Telegram bot. Bot token and chat id are operator secrets. No FCM push.
Impacts: REQ-007, REQ-008.

### D-005 — App platforms
Decision: Web, Android, iOS and macOS from one Flutter codebase.
Impacts: REQ-012..016.

### D-006 — Authentication
Decision: Keep the static bearer token (P1/D-008). Single user, no user accounts or JWT in Phase 2.
Impacts: REQ-009, REQ-010, REQ-012.

### D-007 — Rule management
Decision: Alert rules are created, edited and deleted from the app through a REST CRUD API.
Impacts: REQ-006, REQ-015.

### D-008 — Default seeded rule
Decision: For `drybox-001` / sensor `dht11` / `humidity`: fire when > 30 %RH for 60 min; recover when < 28 %RH for 10 min.
Impacts: REQ-006.

### D-009 — Network exposure on LAN
Decision: Both MQTT and the HTTP API are reachable on the LAN. The API bind address becomes operator-configurable like `MQTT_BIND_ADDR`.
Impacts: §17 action UO-03.

### D-010 — DHT11 sensor id
Decision: `sensor_id = "dht11"` (placement-neutral). A future AHT20 gets its own id.
Impacts: REQ-002, REQ-006.

### D-011 — Telegram message time and scope
Decision: Telegram messages show time in `Asia/Ho_Chi_Minh`. No Telegram notification for missing data while no alert is open; that state is shown only in the app. A dedicated node-offline rule type is deferred.
Impacts: REQ-007, REQ-008.

### D-012 — App language
Decision: Vietnamese and English via ARB localization from the start; the default follows the device locale, and English is used when the locale is neither.
Impacts: REQ-012.

### D-013 — Cleartext HTTP
Decision: Android may use cleartext HTTP in release builds (LAN server without TLS). iOS and macOS allow only local networking (`NSAllowsLocalNetworking`), never arbitrary loads. Public access goes through HTTPS (D-017).
Impacts: REQ-012.

### D-014 — Web token storage
Decision: On web, the token is kept for the session by default. A "Remember on this device" switch stores it persistently, and a warning is shown when the switch is on.
Impacts: REQ-012.

### D-015 — Firmware secrets
Decision: Wi-Fi and MQTT credentials go in a gitignored `secrets.h`, copied by the user from a committed `secrets.example.h` that holds only placeholders. Without `secrets.h` the firmware still builds but refuses to connect.
Impacts: REQ-001.

### D-016 — Visual design and identifiers
Decision: Material 3 with a seed colour, light/dark following the system. Bundle/application id: `io.github.locnguyenhuu0024.envirohub`.
Impacts: REQ-012.

### D-017 — Public exposure through Cloudflare Tunnel
Decision: The user will publish the API and the web app on one HTTPS domain through Cloudflare Tunnel (operator-configured). The backend serves the Flutter web build itself (same origin). MQTT is never published through the tunnel; nodes reach the broker on the LAN.
Impacts: REQ-009, REQ-010, REQ-011.

### D-018 — Protection beyond the static token
Decision: The backend limits failed authentication attempts per client IP, using Cloudflare's client-IP header only from trusted proxies. Cloudflare Access is optional and out of scope.
Impacts: REQ-010.

## Decisions requiring approval with this plan

These are proposed by the coordinator and take effect only when the user approves the plan.

### D-019 — Executor transport (proposed)
Decision: Same as P1/D-013: dispatch each task with direct `codex exec` and explicit `--model` and `-c model_reasoning_effort=`. The coordinator checks scope before and after with `git status`. The effective route is recorded as `UNVERIFIABLE`.

### D-020 — Configuration files executors may create or change (proposed)
Decision:
- Executors may **create** only these new configuration files, without secrets: `firmware/platformio.ini`, `firmware/.gitignore`, `firmware/devices/drybox/include/secrets.example.h`; `app/pubspec.yaml`, `app/analysis_options.yaml`, `app/l10n.yaml` and the platform folders generated by `flutter create`.
- In the task that generates the platform folders, the executor may edit those generated files for the platform settings in REQ-012: the Android manifest and network security config, the iOS/macOS `Info.plist`, and the macOS entitlements.
- `backend/go.mod`/`backend/go.sum` may change only through `go get github.com/gorilla/websocket@v1.5.3` in T08.
- `app/pubspec.yaml`/`pubspec.lock` may change only through `flutter pub add` of the packages listed in the spec §9.
- All other pre-existing configuration stays user-owned. That includes `infrastructure/docker-compose.yml`, `.env.example`, `.env`, `backend/Dockerfile`, the root `.gitignore`, `go.work` and the mosquitto files.

### D-021 — Application-level ping/pong on the realtime stream (user-approved 2026-12-18)
Context: T12 attempt 1 found that browsers cannot observe WebSocket control pings, so a web client cannot apply the REQ-014 rule "silence longer than 2 × heartbeat triggers a reconnect" without reconnecting healthy quiet sockets.
Decision:
- After authentication, a client may send the text frame `{"type":"ping"}`. The server answers that client only with an envelope `{"v":1,"type":"pong","epoch":E,"seq":S,"ts":"...Z","data":{}}`, where `S` is the current per-process sequence (the last allocated broadcast seq, as for `hello`); a pong never increments `seq`.
- The pong is queued in the client's ordered outbound queue under the same lock as broadcasts, so every broadcast with seq ≤ S that the client should receive precedes it. A client whose last seen seq is lower than `pong.seq` has a gap and reloads its snapshot.
- Any inbound application frame from an authenticated client also extends the 60 s read deadline. Other inbound types remain ignored. Control ping/pong keepalive is unchanged.
- Clients send `ping` every `heartbeat_sec`; any server message (including `pong`) resets the client silence timer.
Impacts: REQ-011, REQ-014; `protocol/realtime.md`; ADR-0010; new task T08b before T12.

### D-022 — Delivery statuses on the alert detail endpoint (user-approved 2026-12-18)
Context: T13 attempt 1 found that REQ-015 ("detail including notification statuses") has no data source: `GET /api/v1/alerts/{id}` returns `AlertEvent` only, and REQ-009/OpenAPI (T06) never exposed `notification_deliveries`.
Decision:
- `GET /api/v1/alerts/{id}` returns a new schema `AlertEventDetail` = all `AlertEvent` fields plus `deliveries`: an array (possibly empty) of `{channel, kind, status, attempts, last_error, created_at, next_attempt_at, sent_at}` for that event, ordered by `created_at, id`. `last_error` is the stored code (`timeout|network|http_429|http_4xx|http_5xx|not_configured|cooldown|rule_notifications_disabled|...`) or null; nullable timestamps are null when unset. No token, chat id, URL or message text.
- `GET /api/v1/alerts` (list), `POST /api/v1/alerts/{id}/ack` and the realtime `alert` payload are unchanged (`AlertEvent`). The app re-fetches the detail when it opens a detail view or receives an `alert` event for that id.
- Additive only; no migration.
Impacts: REQ-009, REQ-015; `protocol/openapi.yaml`; new task T06b before T13.

### D-023 — Transfer Phase 2 ownership back to macOS (user-confirmed 2026-12-18)

Decision: Resume T13 and Phase 2 verification in `/Users/locnguyen/projects/enviro-hub` on `feature/phase2-first-node` at `a970c2d`. The user confirmed there is no active T13 executor on Windows. Retain the r4 product scope and E2 Sol/low route. The approved macOS verification can run on this host.

### D-024 — Disposable integration test artifacts (user-confirmed 2026-12-18)

Decision: The coordinator may run the repository scripts for TEST-007 and TEST-008 and let them create disposable test credentials under `secrets/` and remove volumes created for the disposable test stack. The scripts use the test credentials as opaque inputs. Production and operator-owned credentials, configuration, and volumes remain outside this authorization.

## Coordinator technical choices (non-product; approved with the plan)

- C-001: Quality semantics shared by firmware and the rule engine: `good`, `uncertain` and `out_of_range` values are evaluated by rules. `sensor_error` (null value) counts as missing data, never as normal.
- C-002: DHT11 quality mapping: RH 20..90 is `good`; RH 0..<20 or >90..100 is `out_of_range` (value kept). Temperature outside 0..50 °C is `out_of_range`. RH and T both exactly 0, RH outside 0..100, or a failed read after one retry give `sensor_error`. The first reading after boot is `uncertain`.
- C-003: Rule-engine freshness: a series is stale when the newest valid sample's `received_at` is older than `3 × sample_interval_sec` (same threshold as P1/D-011). A gap larger than that inside a window breaks a run.
- C-004: Rule-engine feeding: an evaluation after each committed ingest (non-blocking hook) plus a 15 s ticker. Each evaluation is recomputed from stored measurements, so it is restart-safe.
- C-005: Default `cooldown_sec` = 600 for rules created without one; the seeded rule uses 600.
- C-006: WebSocket authentication is a first-message `auth` frame or an `Authorization` header. The token is never put in a query string.
- C-007: Chart data: 1 h uses raw `/history`; 24 h uses `/series` with a 300 s bucket; 7 d uses a 1800 s bucket.
- C-008: Failed-auth limiter: 10 failures within 10 min from one client IP give HTTP 429 (or WebSocket close 4429) for 15 min. In-memory state, reset on restart.
- C-009: The overview uses `GET /devices` plus `/devices/{id}/latest` per device (N+1 accepted for small node counts; no new aggregate endpoint).
- C-010: Firmware heartbeat every 60 s. Offline ring buffer of 360 samples. NTP server is configurable, defaulting to `pool.ntp.org`. MQTT library 256dpi/arduino-mqtt (QoS1 publish with PUBACK).
- C-011: Telegram messages are plain text (no parse mode). At-least-once delivery through a database outbox; a rare duplicate after a crash is accepted.

- C-012: Boot-counter recovery (spec REQ-003 r2): when one slot exists but is invalid, issue `valid + 2` and write it to both slots, so repeated corruption of either slot can never repeat an issued counter. Gaps are allowed. A persistent write failure is reported with `boot_counter_unpersisted` and excluded from the strictness guarantee.

## Change Log

| Revision | Change | Reason |
|---|---|---|
| r1 | Initial ledger | Phase 2 planning |
| r2 | Added C-012 | T09 boot-counter contract gap |
| r4 | Added D-022 (delivery statuses on alert detail) | T13 attempt 1 BLOCKED on missing delivery data; user-approved 2026-12-18 |
| r5 | Added D-023 (owning checkout transfer) | User-confirmed 2026-12-18 |
| r3 | Added D-021 (application-level ping/pong) | T12 attempt 1 BLOCKED on browser-invisible control pings; user-approved 2026-12-18 |
