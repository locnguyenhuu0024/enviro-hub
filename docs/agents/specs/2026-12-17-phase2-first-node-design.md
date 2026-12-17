# Design Specification: Phase 2 — First node and UI

Status: READY_FOR_PLAN
Date: 2026-12-17
Tier: L
Decision Ledger: `docs/agents/decisions/2026-12-17-phase2-first-node-decisions.md`

## 1. Objective

Requested outcome:
- A real ESP8266 + DHT11 drybox node (`drybox-001`) publishes v1 telemetry to the Phase 1 stack.
- The backend evaluates threshold alert rules with dwell and hysteresis. It notifies in-app and through Telegram, and pushes live updates over WebSocket.
- A Flutter app (Web, Android, iOS, macOS) shows a live dashboard, device detail, history charts, an alert center, rule management and settings.
- The stack can be published safely on one HTTPS domain through Cloudflare Tunnel.

Success conditions:
- AC-001..AC-020 pass with the evidence named in §19.
- No secret is committed. No protected configuration file is read or changed by an agent beyond D-020.

## 2. Current State

### Observed Facts

| ID | Source | Observation |
|---|---|---|
| OBS-001 | `backend/internal/httpapi/router.go` `New`, `authenticate` | Routes: `GET /api/v1/devices`, `/devices/{id}`, `/latest`, `/history`, `/healthz`, `/readyz`, plus a catch-all 404. Bearer auth wraps every `/api/v1/*` request including OPTIONS. No CORS, no WebSocket, no static file serving. |
| OBS-002 | `backend/internal/store/store.go` `Ingest` | One transaction per message. Returns `IngestResult{Regression}`. It does not say which latest rows advanced. |
| OBS-003 | `backend/internal/ingest/ingest.go:182-189` | Health `rssi`, `uptime_sec`, `free_heap` are stored as metrics of the node sensor (`_node`, driver `firmware`). |
| OBS-004 | `backend/internal/httpapi/parameters.go` | History: `metric` required, range ≤ 31 days, limit default 500 and max 5000, keyset cursor. |
| OBS-005 | `protocol/metric_types.json` | 22 metric types: numeric plus boolean `motion`/`door_state`. Canonical units are ASCII codes (P1/C-001). No registry endpoint exists. |
| OBS-006 | `protocol/protocol_test.go` | Validates every `protocol/fixtures/{valid,invalid}/<kind>__*.json` against the schemas. New fixtures are covered automatically. |
| OBS-007 | Phase 1 spec Appendix A, `protocol/mqtt-topics.md` | Wire contract: topics, QoS and retain, `boot_counter` (P1/D-005), `timestamp` only when `time_quality=synced`, `sensor_error` ⇒ `value:null`, LWT `status=offline` retained, payload cap 8 KiB in backend. |
| OBS-008 | `gorilla/websocket v1.5.3` in module cache, imported by `paho.mqtt.golang` | No WebSocket library is imported directly by backend source. |
| OBS-009 | Local toolchain | Go 1.27.1, Docker 29.8.2 (OrbStack), Flutter 3.47.5 / Dart 3.13.4, Xcode 27, Chrome, PlatformIO 6.2.0. `flutter doctor` warns on the Android toolchain. |
| OBS-010 | `docs/smart-drybox.md` §5, §7 | DHT11 DATA on D5/GPIO14. DHT11 cannot confirm RH below 20 %. Sampling 60 s. |

### Hypotheses

| ID | Hypothesis | Status |
|---|---|---|
| HYP-001 | `go get github.com/gorilla/websocket@v1.5.3` resolves offline from the module cache. | UNCONFIRMED (needs network otherwise; T08 stop condition) |
| HYP-002 | `flutter build apk` may fail because of the Android toolchain warning. | UNCONFIRMED (APK build is best-effort, see §13) |

## 3. Scope

### In Scope
- Firmware for ESP8266 + DHT11 (build also for ESP32), native unit tests, firmware-generated protocol fixtures, README with flashing and a hardware-in-loop checklist.
- Backend:
  - alert rules CRUD;
  - alert events list and ack;
  - rule engine;
  - Telegram notifier with outbox;
  - metric registry, series aggregation and system info endpoints;
  - WebSocket stream;
  - CORS allowlist;
  - same-origin serving of the web build;
  - failed-auth limiter with trusted-proxy client IP.
- Flutter app under `app/`: settings, dashboard, device detail, history charts, alert center, rule management, vi/en localization, light/dark.
- OpenAPI updates and ADRs for the new decisions.

### Out of Scope
Users/JWT, TLS on the broker, Cloudflare Access, push notifications (FCM), node-offline rule type, aggregates or retention jobs, locations, cameras, printers, OTA, commands/config-set, AHT20/SHT drivers, Nginx, publishing the app to stores.

## 4. Clarifications and Decisions

Open questions: N/A.
Resolved decisions: D-001..D-018. Proposed with this plan: D-019, D-020.
Coordinator choices: C-001..C-011.

## 5. Requirements

### Firmware

#### REQ-001 — Firmware build and configuration
- **Structure:** firmware lives under `firmware/` as a PlatformIO project with three environments:
  - `drybox_esp8266`: board `nodemcuv2`, LittleFS;
  - `drybox_esp32`: board `esp32dev`, build-only;
  - `native`: host unit tests (Unity).
- **Pinning:** library and platform versions are pinned exactly.
- **Credentials (D-015):** they come only from a gitignored `firmware/devices/drybox/include/secrets.h`. It defines the Wi-Fi SSID and password, the broker host and port, the MQTT username and password, and the NTP server. A committed `secrets.example.h` holds `<SET_BY_USER>` placeholders.
- **Missing `secrets.h`:** the build uses the example and defines `ENVIRO_PLACEHOLDER_CONFIG`. At runtime the node logs a serial error every 10 s and never connects.

#### REQ-002 — Wire contract
- The firmware MUST emit exactly the v1 contract (OBS-007), for node `drybox-001`, sensor `dht11` (driver `dht11`, D-010) with metrics `temperature` (`Cel`) and `humidity` (`%RH`), and `sample_interval_sec: 60`.
- **Topics and QoS:**
  - telemetry: QoS1, not retained;
  - heartbeat: every 60 s, QoS0;
  - metadata: on every connect, QoS1, retained;
  - status online: published after metadata, QoS1, retained;
  - LWT: `status` offline with reason `connection lost`, QoS1, retained.
- **Identifiers:** client id and username are both `drybox-001`.
- **boot fields:** `boot_id` is random per boot and matches `^[A-Za-z0-9]{4,32}$`. `sequence` starts at 0 each boot and increases by one per sample.
- **Values:** rounded to 1 decimal. No NaN or Inf. No duplicate `(sensor_id, type)` pair. Serialized payloads are ≤ 1 KiB.
- **Health:** `rssi` is omitted when outside -127..0. `uptime_sec` comes from a 64-bit timer, clamped to uint32. `free_heap` is included.
- **Timestamp:** `timestamp` (format `YYYY-MM-DDTHH:MM:SSZ`, the sample time) appears only when the clock is NTP-synced. Otherwise the key is omitted and `time_quality` is `unsynced`.

#### REQ-003 — Boot counter persistence
- The counter is stored in two A/B records, each `{magic, version, counter, crc32}` (LittleFS files on ESP8266, NVS keys on ESP32). Gaps in the counter are allowed; only strict increase matters (C-012).
- **On boot:** read both records, then compute `next` (saturating at 2^32-1):
  - both records valid → `next = max + 1`, written to the slot holding the smaller value (either slot on a tie);
  - exactly one record valid and the other record **exists but is invalid** (torn write or corruption) → `next = valid + 2`, written to **both** slots, the invalid one first;
  - exactly one record valid and the other absent (early boots) → `next = valid + 1`, written to the absent slot;
  - no record and no files → `next = 1` (first boot);
  - records exist but none is valid, or the filesystem had to be formatted → `next = 1`, written to both slots, and the first online status carries `reason: "boot_counter_reset"`.
- Each write is read back and verified. The counter is used once at least one verified write of `next` succeeded.
- **Write still fails after 3 retries:** use `max_known + 2` in RAM, with `reason: "boot_counter_unpersisted"`. Strict increase across a later reboot is not guaranteed in this case; it is reported, not hidden.

#### REQ-004 — Runtime robustness
- **Link handling:** a non-blocking link state machine: Wi-Fi → MQTT → online. Exponential backoff with full jitter (1 s base, 60 s cap, reset on success). Keepalive 30 s. Connect and socket timeouts ≤ 3 s.
- **Offline buffering:** all telemetry goes through a RAM ring buffer of 360 samples.
  - When full, it drops the oldest and counts the drop.
  - It drains oldest-first, at most 10 per loop.
  - A sample is removed only after its PUBACK.
  - Each sample keeps its own sequence, timestamp and time quality.
  - Heartbeats are never buffered.
- **Watchdog:** fed in `loop()`. The node restarts after 60 min without an MQTT session.
- **Sensor reads:**
  - DHT11 every 60 s using a millis scheduler.
  - A failed read is retried once after 2.1 s. If it still fails, the node emits `sensor_error` with null values (C-002) and the message is still published.
  - Quality mapping follows C-002.

### Backend

#### REQ-005 — Store hook for advanced latest rows
- `store.Ingest` MUST also return the `(sensor_id, metric)` series whose latest row actually advanced.
- `ingest.Handler` MUST accept an optional `OnCommitted` callback, invoked only after a successful commit. The callback must not block ingest: it does a coalescing, non-blocking send, and drops when the buffer is full.
- Phase 1 ingest semantics are otherwise unchanged.

#### REQ-006 — Alert rules: data and CRUD
- **Migration `00003_alerts.sql`** creates:
  - `alert_rules`;
  - `alert_states` with primary key `(rule_id, sensor_id)`;
  - `alert_events`, with a partial unique index ensuring at most one firing event per rule and sensor;
  - `notification_deliveries`, with a unique key on `(alert_event_id, channel, kind)`.
  Columns follow §6.
- **Migration `00004_seed_default_rule.sql`** inserts the D-008 rule with `seed_key = 'drybox-001-dht11-humidity'` and `ON CONFLICT DO NOTHING`. Its down migration deletes by `seed_key`. `node_id` has no foreign key, because nodes are provisioned after migrations run.
- **Endpoints** (OpenAPI §9): `GET/POST /api/v1/alert-rules`, `GET/PUT/DELETE /api/v1/alert-rules/{rule_id}`.
- **Validation:**
  - `name` 1..100 characters.
  - `metric` must exist in the registry with numeric `data_type`.
  - `operator` is `gt` or `lt`, and `recovery.operator` is its opposite.
  - Hysteresis:
    - for `gt`: `recovery.threshold ≤ threshold`;
    - for `lt`: `recovery.threshold ≥ threshold`.
  - Thresholds finite. `duration_sec` and `recovery.duration_sec` 0..604800. `cooldown_sec` 0..86400 (default 600, C-005).
  - `node_id` must match the Phase 1 node id regex and exist when created through the API.
  - `sensor_id` is a sensor key or null (null means every sensor of the node reporting that metric).
- **Request handling:**
  - Bodies must be `application/json` (otherwise 415) and ≤ 16 KiB (otherwise 413). Unknown fields → 400.
  - Validation errors return 400 problem+json with `errors: [{field, message}]`.
  - PUT is a full replace and requires the current `version`; a mismatch returns 409.
  - More than 200 rules → 409.
  - Unknown id → 404.
  - DELETE returns 204 and resolves any open event with `rule_deleted`.

#### REQ-007 — Rule engine
- **State machine:** per `(rule, sensor)` series, implementing §8.2 exactly. Inputs are the stored measurements in the window, ordered by `(effective_at, boot_counter, sequence)`. Quality semantics follow C-001; freshness and run breaking follow C-003.
- **Triggers:** evaluation runs from the REQ-005 hook and from a 15 s ticker (C-004).
- **Transactions:** each transition commits state, event and outbox rows in one transaction. The WebSocket broadcast happens after the commit.
- **Restart:** state is recomputed from history. An open firing event stays open.
- **Data that must never resolve an alert:** stale data, `sensor_error` values, and late data.
- **Rule edits and node disable:**
  - A rule edit that changes only thresholds or durations keeps the open event.
  - An edit that changes node, sensor or metric resolves the open event with `rule_changed`.
  - Disable resolves it with `rule_disabled`, and delete with `rule_deleted`.
  - Disabling a node resolves it with `node_disabled`.
  - None of these four resolutions sends a Telegram message.
- **Cooldown:** a new fired event within `cooldown_sec` of the previous fired delivery for the same rule and sensor is recorded, but its Telegram delivery is `suppressed`.

#### REQ-008 — Telegram notifier
- **Configuration:**
  - Enabled only when both `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` are set.
  - If exactly one is set, the server refuses to start, naming the variable but never its value.
  - If neither is set, deliveries are written as `suppressed` with reason `not_configured`.
  - `TELEGRAM_API_BASE_URL` defaults to `https://api.telegram.org` and is overridable for tests.
- **Worker:**
  - Claims pending outbox rows with `FOR UPDATE SKIP LOCKED`, every 5 s and on wake.
  - Sends `POST {base}/bot{token}/sendMessage` with `{chat_id, text, disable_web_page_preview:true}` as plain text, with a 10 s timeout.
- **Retry:**
  - 429: honour `retry_after`.
  - 5xx or network error: back off 5 s, 30 s, 2 min, 10 min, 30 min, then hourly, up to 10 attempts or 24 h, then `failed`.
  - 400/401/403: `failed` immediately.
- **Delivery kinds:** `fired`, `resolved`, `data_stale` (only for an open event, once per event), and `test`. Ingest is never blocked.
- **Message text** (time in `Asia/Ho_Chi_Minh`, D-011, using embedded tzdata):
  - Fired: `[EnviroHub] CẢNH BÁO drybox-001/dht11 humidity 34.0 %RH > 30 trong ≥60 phút (từ 17/12 14:30). Rule: <name>`
  - Resolved: `[EnviroHub] ĐÃ HỒI PHỤC drybox-001/dht11 humidity 27.0 %RH < 28 trong ≥10 phút. Kéo dài 2h14m`
  - Data stale: `[EnviroHub] MẤT DỮ LIỆU drybox-001/dht11 humidity — cảnh báo vẫn mở, giá trị cuối 33.0 %RH lúc 15:02`
  - Test: `[EnviroHub] Tin nhắn thử`
- **Secrets:** the token and chat id never appear in logs, the database, or HTTP responses. Errors are mapped to codes (`timeout`, `network`, `http_429`, `http_4xx`, `http_5xx`) before they are logged or stored.

#### REQ-009 — Read endpoints for the app
- `GET /api/v1/metrics` returns the registry: `{items:[{key, display_name, unit, data_type}]}`.
- `GET /api/v1/system` returns `{version, telegram_configured, realtime_path:"/api/v1/stream"}`.
- `POST /api/v1/notifications/telegram/test` returns 202 and queues a `test` delivery, or returns 409 when Telegram is not configured.
- `GET /api/v1/devices/{id}/series?metric=&sensor_id=&from=&to=&bucket_sec=`:
  - Numeric metrics only. `bucket_sec` 60..86400. At most 1000 buckets and a range of at most 31 days, otherwise 400.
  - Buckets are computed with `date_bin` on `effective_at` (origin = Unix epoch). Empty buckets are omitted.
  - Each item is `{bucket_start, count, min, max, avg, error_count}`, where `sensor_error` rows count only in `error_count`.
- `GET /api/v1/alerts?state=firing|resolved|all&node_id=&rule_id=&from=&to=&limit=1..200(50)&cursor=`:
  - Ordered by `triggered_at` desc, then `id` desc, with a keyset cursor.
  - Also `GET /api/v1/alerts/{id}`.
  - `POST /api/v1/alerts/{id}/ack` is idempotent. It sets `acknowledged_at` and does not resolve the event.

#### REQ-010 — HTTP edge for public exposure
- **CORS:**
  - Middleware placed before auth.
  - Uses the `CORS_ALLOWED_ORIGINS` allowlist, comma-separated. When it is empty, no CORS headers are sent.
  - For an allowlisted origin, OPTIONS preflight returns 204 with no token required.
  - Headers sent: `Access-Control-Allow-Origin: <origin>` and `Vary: Origin`. Allowed methods: GET, POST, PUT, DELETE. Allowed headers: Authorization, Content-Type. Max-Age 600. No credentials.
- **Failed-auth limiter (C-008):**
  - Keyed by client IP.
  - Client IP is taken from `CF-Connecting-IP` only when `RemoteAddr` is inside `TRUSTED_PROXY_CIDRS` (comma-separated CIDRs, default empty). Otherwise it is `RemoteAddr`.
  - Covers both REST bearer failures and WebSocket auth failures. Locked clients get 429 problem+json with `Retry-After`.
  - A successful authentication does not reset the window.
- **Same-origin web serving:** when `WEB_DIR` is set, the server serves the static files in it at `/`.
  - Non-API GET paths without a matching file fall back to `index.html`.
  - `/api/*`, `/healthz` and `/readyz` keep their current behaviour.
  - `index.html` is sent with `Cache-Control: no-cache`.
  - When `WEB_DIR` is unset, `/` behaves as in Phase 1 (404).
- **Address:** the HTTP listen address stays `HTTP_ADDR`. Exposure is decided by the compose port binding (UO-03).

#### REQ-011 — WebSocket stream
- **Endpoint:** `GET /api/v1/stream`, exempted by exact path from header-auth middleware. Every other `/api/v1/*` path stays protected.
- **Origin:** if an `Origin` header is present, it must either equal `scheme://Host` of the request (same origin, also behind the tunnel) or be in `CORS_ALLOWED_ORIGINS`. Otherwise the server answers 403.
- **Auth:** either an `Authorization: Bearer` header, or a first message `{"type":"auth","token":"..."}` within 5 s. The token is compared in constant time.
  - Failure closes with 4401 and counts toward the REQ-010 limiter.
  - A locked client gets close 4429.
- **Limits:** at most 32 clients. Inbound messages ≤ 4 KiB.
- **Keepalive:** WebSocket ping every 25 s, read deadline 60 s.
- **Envelope:** `{"v":1,"type":T,"epoch":E,"seq":N,"ts":"...Z","data":{...}}`.
  - `epoch` is random per process.
  - `seq` is a uint64 that increases by one per broadcast, per process.
- **Server message types:**
  - `hello` `{heartbeat_sec:25}`, sent first, after auth;
  - `measurement` (a latest item plus `node_id` and `effective_at`), only when latest advanced;
  - `liveness` `{node_id, state, last_seen_at}`, from a 10 s diff watcher;
  - `alert` `{transition: fired|resolved|data_stale|acked, event}`;
  - `alert_state` `{rule_id, sensor_id, state, since}`;
  - `rule` `{change: created|updated|deleted, rule_id, version}`;
  - `resync_required`.
- **Client message types:** `auth`, `ping`.
- **Slow clients:** each client has a 256-message buffer and a 10 s write deadline. On overflow the server sends `resync_required` if possible, then closes with 4008. Ingest and the rule engine never block on clients.

### App

#### REQ-012 — App foundation
- **Project:** a Flutter project under `app/`, generated with `flutter create --org io.github.locnguyenhuu0024 --project-name envirohub --platforms=web,android,ios,macos`.
- **Stack:** Riverpod (without code generation), `go_router`, `http`, `web_socket_channel`, `flutter_secure_storage`, `fl_chart`, `intl` and `flutter_localizations`, with ARB files `vi` and `en` (D-012).
- **Theme:** Material 3 with a seed colour, light/dark/system.
- **Settings screen:**
  - Fields: server base URL and API token. "Test connection" calls `/healthz`, then `/api/v1/system`.
  - The token is stored in secure storage on iOS, Android and macOS.
  - On web it is kept for the session, unless "Remember on this device" is on, in which case it is stored persistently and a warning is shown (D-014).
  - A warning is shown for `http://` URLs whose host is not private or loopback.
  - On web, when the app is served same-origin, the server URL defaults to the page origin.
- **First run:** a route guard opens Settings while there is no configuration.
- **Errors:** a 401 response sends the user to Settings with a message.
- **Platform files:**
  - Android: `INTERNET` permission and cleartext allowed in release (D-013).
  - iOS: `NSAllowsLocalNetworking` plus `NSLocalNetworkUsageDescription`.
  - macOS: `com.apple.security.network.client` in both entitlements files, plus `NSAllowsLocalNetworking`.
  - Arbitrary loads are never enabled.

#### REQ-013 — Dynamic metric rendering
- Cards and tiles are built from `/latest` items grouped by sensor, with labels and units taken from `/api/v1/metrics`. No metric name is hardcoded.
- Unit display mapping: `Cel` → °C, `%RH` → % RH, `lx` → lux. Unknown units are shown raw.
- Quality:
  - `sensor_error` or a null value shows an error chip, never `0`, and charts show a gap;
  - `out_of_range` shows the value with a warning style;
  - `uncertain` shows the value with a `~` marker.
- Time: `measured_at` null (unsynced) shows an "unsynced clock" marker, and ages use `received_at`.
- Liveness:
  - The badge is recomputed locally every 10 s from `last_seen_at` and `stale_after_sec` / `offline_after_sec`.
  - Values of stale or offline devices are dimmed and labelled "last known".
  - Status is never shown by colour alone.
- RSSI is shown as signal bars plus dBm. `uptime` and `free_heap` go in a "Device health" section.

#### REQ-014 — Dashboard, detail, history and realtime
- **Screens:**
  - Overview: device cards (C-009).
  - Device detail: sensors and metrics.
  - History: 1 h / 24 h / 7 d charts per C-007, with the `effective_at` axis in local time.
- **Realtime client:**
  - States: connecting → live → reconnecting → offline, with a banner.
  - Backoff 1 s up to 30 s, with ±20 % jitter, reset after 60 s stable. A "Retry now" button.
- **On every connect:**
  1. Authenticate.
  2. On `hello`, buffer events.
  3. Reload the REST snapshot.
  4. Apply buffered events.
- **Merging:** per `(node, sensor, metric)`, keep the reading with the newer `(boot_counter, sequence)`, falling back to `received_at`.
- **Gaps and silence:** an `epoch` change or a `seq` gap triggers one debounced snapshot reload. Silence longer than 2 × heartbeat triggers a reconnect.
- **Lifecycle:**
  - Mobile: close 30 s after the app is paused, reconnect on resume.
  - Web: close after the tab has been hidden for 60 s.
  - macOS: stay connected.
- **Live charts:** a history chart whose range ends at "now" appends raw points live. Bucketed series refresh every 5 min.

#### REQ-015 — Alert center and rule management
- **Alert center:**
  - Firing and resolved lists from `/api/v1/alerts`, with paging, acknowledge, and detail including notification statuses.
  - A badge counts firing alerts.
- **Rule management:**
  - List, create, edit, delete and enable/disable rules.
  - The form validates the same rules as REQ-006 on the client and maps server `errors[]` to fields.
  - A 409 version conflict reloads the rule and informs the user.
  - Deleting a rule with an open alert asks for confirmation.
- **Settings:** shows `telegram_configured` and offers "Send test message".

#### REQ-016 — App states and accessibility
- Every async screen has loading, empty, error (problem detail plus Retry) and "showing previous data" states. Data already shown is never blanked on a refresh error.
- Semantics labels on value tiles and badges. Touch targets ≥ 48 dp. No overflow at text scale 2.0 or at 360 px width. Keyboard focus traversal on web and macOS.
- Layout:
  - Bottom navigation below 600 px.
  - Navigation rail from 600 px.
  - Master-detail at ≥ 840 px.

## 6. Data Contract

### `alert_rules`
- `id bigserial` PK, `seed_key text UNIQUE NULL`, `name text NOT NULL`, `enabled bool NOT NULL DEFAULT true`.
- Scope: `node_id text NOT NULL` (regex check), `sensor_key text NULL`, `metric_type_id` FK → `metric_types`.
- Condition: `operator text CHECK (gt|lt)`, `threshold float8`, `duration_sec int`.
- Recovery: `recovery_operator text`, `recovery_threshold float8`, `recovery_duration_sec int`.
- `cooldown_sec int DEFAULT 600`, `notify_telegram bool DEFAULT true`.
- `version int NOT NULL DEFAULT 1` (incremented on every PUT), `created_at`, `updated_at`.
- CHECK constraints mirror REQ-006.

### `alert_states`
- `(rule_id FK ON DELETE CASCADE, sensor_id FK)` is the primary key.
- `state text CHECK (normal|pending|firing|recovering|no_data)`, `since timestamptz`, `active_event_id NULL`, `last_value float8 NULL`, `last_effective_at NULL`, `updated_at`.

### `alert_events`
- `id`, `rule_id FK ON DELETE SET NULL`, `rule_snapshot jsonb` (name, condition, recovery and cooldown at fire time).
- Series: `node_id`, `sensor_key`, `metric_key`, `unit`.
- `state CHECK (firing|resolved)`.
- Trigger: `triggered_at`, `trigger_value`, `trigger_effective_at`.
- Resolution: `resolved_at NULL`, `resolution NULL CHECK (recovered|rule_disabled|rule_deleted|rule_changed|node_disabled)`, `resolve_value NULL`.
- `data_stale_since NULL`, `acknowledged_at NULL`, `revision int`, incremented on every change.
- `UNIQUE (rule_id, sensor_key) WHERE state = 'firing'`.

### `notification_deliveries`
- `id`, `alert_event_id FK NULL` (NULL only for kind `test`), `channel text CHECK ('telegram')`.
- `kind CHECK (fired|resolved|data_stale|test)`, `status CHECK (pending|sending|sent|failed|suppressed)`.
- `attempts int`, `next_attempt_at`, `last_error text NULL` (code only), `created_at`, `sent_at NULL`.
- `UNIQUE (alert_event_id, channel, kind)`.

### Time and window semantics
- Windows use `effective_at` (P1/C-002). Freshness uses `received_at`.
- **Worked example:** rule `> 30` for 3600 s, interval 60 s.
  - Samples 31.0 arrive every 60 s from 10:00:00 to 11:00:00 inclusive (61 samples). The run start is 10:00:00.
  - At 11:00:00, `now − run_start = 3600 s ≥ 3600` → fires once. Event `trigger_value = 31.0`.
  - If the 10:30 sample were missing (a 120 s gap, still < 180 s), the run would not break.
  - If 10:30–10:33 were missing (a 240 s gap > 180 s), the run would restart at 10:34 → no fire at 11:00.

## 7. Cross-Layer Mapping

| Semantic | Persistence | API | Realtime | Flutter | Firmware |
|---|---|---|---|---|---|
| Series identity | `sensors.sensor_key` + `metric_types.key` | `sensor_id`, `metric` | `data.sensor_id`, `data.metric` | merge key `(node, sensor, metric)` | `sensor_id:"dht11"`, `type` |
| Ordering | `boot_counter`, `sequence` | latest item fields | `measurement` fields | merge rule REQ-014 | REQ-002/003 |
| Quality | `quality` + null value | `quality`, `value:null` | same | REQ-013 | C-002 |
| Alert lifecycle | `alert_events.state`, `revision` | `AlertEvent` | `alert`, `alert_state` | Alert center | — |
| Rule version | `alert_rules.version` | `version`, 409 | `rule` | form conflict handling | — |

## 8. Proposed Design

### 8.1 Flow
```text
DHT11 → firmware (ring buffer) → MQTT (LAN) → ingest (P1) ─commit─┬→ OnCommitted → engine queue
                                                                  └→ realtime hub (measurement)
engine (hook + 15 s ticker) → tx{alert_states, alert_events, notification_deliveries} → realtime hub (alert, alert_state)
outbox worker → Telegram API
HTTP: CORS → client-IP/limiter → auth → routes (REST, /api/v1/stream, static WEB_DIR)
Cloudflare Tunnel (operator) → HTTPS domain → backend :8080 (API + web, same origin)
```

### 8.2 Rule-engine state machine

| From | Condition | To | Side effects |
|---|---|---|---|
| normal / no_data | fresh, and a run satisfying `condition` has started | pending (`since` = run start) | `alert_state` |
| pending | `now − run_start ≥ duration_sec` and fresh | firing | insert event; outbox `fired` (`suppressed` if within cooldown or Telegram is disabled for this rule); `alert` |
| pending | run broken by a value, sensor_error or a gap | normal | `alert_state` |
| normal / pending | not fresh | no_data | `alert_state`; no notification (D-011) |
| firing | a run satisfying `recovery` has started | recovering | `alert_state` |
| firing / recovering | not fresh, for the first time for this event | unchanged; `data_stale_since` set | outbox `data_stale` once; `alert` |
| recovering | `now − recovery_run_start ≥ recovery_duration_sec` and fresh | normal | event resolved (`recovered`); outbox `resolved`; `alert` |
| recovering | value no longer satisfies `recovery` | firing | `alert_state` |
| any | rule disabled / deleted / scope changed, node disabled | normal (or row removed) | open event resolved with that reason; `alert` only |

- **Restart:** load state and open events, then recompute.
- **Gaps across a backend outage** break runs, so a pending or recovering series must build a fresh run.
- **Duration 0** fires or recovers on the first qualifying fresh sample.

## 9. Interfaces and Contracts

### Public API
- `protocol/openapi.yaml` gains:
  - the endpoints in REQ-006, REQ-009 and REQ-011;
  - the schemas `AlertRule`, `AlertRuleInput`, `AlertEvent`, `SeriesResponse`, `MetricType`, `SystemInfo`, `ValidationProblem`;
  - the 409/413/415/429 responses.
- The `/api/v1/stream` contract is documented in `protocol/realtime.md` (new).

### Internal interfaces
- `store.IngestResult.LatestAdvanced []SeriesKey`.
- `ingest.Handler.OnCommitted func(nodeID string, r store.IngestResult)`.
- `alerting.Engine` with `Run(ctx)`, `Notify(nodeID)` and `ResolveForRule(ctx, ruleID, reason)`.
- `notify/telegram.Worker` with `Run(ctx)` and `Wake()`.
- `realtime.Hub` with `Broadcast(type, data)` and `ServeHTTP`.

### Environment variables (backend; operator-supplied, see §17)

| Variable | Purpose |
|---|---|
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` | Telegram credentials |
| `TELEGRAM_API_BASE_URL` | Telegram API base, for tests |
| `CORS_ALLOWED_ORIGINS` | CORS and WebSocket origin allowlist |
| `TRUSTED_PROXY_CIDRS` | Proxies whose `CF-Connecting-IP` is trusted |
| `WEB_DIR` | Directory of the Flutter web build to serve |
| `APP_VERSION` | Version reported by `/system`; optional, defaults to `dev` |

### Dependencies
- Backend adds only `github.com/gorilla/websocket v1.5.3` (D-020).
- App packages are exactly those in REQ-012, plus dev dependencies `flutter_lints` and `integration_test` (SDK).
- Firmware: `256dpi/arduino-mqtt`, `bblanchon/ArduinoJson@7`, `adafruit/DHT sensor library` + `adafruit/Adafruit Unified Sensor`, pinned exactly.

### Authorization
- The static bearer token is required for every `/api/v1/*` route.
- The stream uses token auth per REQ-011.
- `/healthz`, `/readyz` and the static files are public.

## 10. Invariants

- INV-001: Phase 1 invariants hold: idempotent ingest, latest never regresses, whole-message reject, and no secret in the repo.
- INV-002: A sensor error is never stored or displayed as 0, and never satisfies a rule condition or recovery.
- INV-003: Stale data never resolves an alert. At most one firing event exists per `(rule, sensor)`.
- INV-004: Ingest and the rule engine never block on WebSocket clients or Telegram.
- INV-005: The API token, Telegram token and chat id never appear in logs, the database, API responses or committed files.
- INV-006: Every `/api/v1/*` route except the exact `/api/v1/stream` path still requires the bearer header.
- INV-007: The app renders metrics from the registry and data, never from hardcoded metric names.

## 11. Edge Cases

- EDGE-001 — DHT11 read fails twice: telemetry has both metrics with `value:null`, `quality:sensor_error`. The engine treats them as missing, and the app shows an error chip.
- EDGE-002 — RH reads 15 % on the DHT11: quality `out_of_range` with the value kept. The rule can recover with it.
- EDGE-003 — Broker down for 10 min: the LWT shows offline within about 45 s. After reconnect, buffered samples arrive in order, with no duplicate rows and no latest regression.
- EDGE-004 — Firing alert, then the node goes offline: it stays firing. One `data_stale` delivery. No resolve.
- EDGE-005 — Value 29 during recovering (hysteresis band, not < 28): no resolve, back to firing.
- EDGE-006 — Late synced samples fill an older gap: picked up on the next evaluation. An alert already fired is never retracted.
- EDGE-007 — Unsynced backlog: points sit at `received_at`, so they cannot satisfy a window early.
- EDGE-008 — Rule edited while firing (threshold only): the event stays open, and the new thresholds apply on the next evaluation.
- EDGE-009 — Telegram 429 with `retry_after: 7`: the next attempt is not before 7 s.
- EDGE-010 — Telegram not configured: deliveries `suppressed/not_configured`. In-app alerts work. The test endpoint returns 409.
- EDGE-011 — WebSocket client too slow: `resync_required`, then close 4008. Ingest latency is unaffected.
- EDGE-012 — Backend restart while the app is connected: new `epoch`. The app reloads the snapshot exactly once.
- EDGE-013 — Request through the tunnel with a spoofed `CF-Connecting-IP` from an untrusted address: the header is ignored and the limiter keys on `RemoteAddr`.
- EDGE-014 — 11th wrong token within 10 min: 429 with `Retry-After`, even for a correct token, until the lock expires.
- EDGE-015 — Web app opened over `https` calling an `http` API: the browser blocks mixed content, and the app shows a specific message.
- EDGE-016 — Rule for a node that is not provisioned yet (the seed): no FK error. The engine treats it as `no_data`.
- EDGE-017 — `secrets.h` missing: the firmware builds and never attempts a connection.
- EDGE-018 — `WiFi.RSSI()` returns 31 while disconnected: `rssi` is omitted, so the message is still valid.

## 12. Failure Semantics

| Failure | Response | Allowed side effects | Forbidden |
|---|---|---|---|
| Invalid rule body | 400 `errors[]` | none | partial write |
| Version conflict | 409 | none | silent overwrite |
| Telegram half-configured | exit 1 at startup | error naming the variable | printing the value |
| Telegram permanent error | delivery `failed` | log a code | retry loop, token in log |
| Engine DB error | log; retry on the next tick | none | partial transition |
| WebSocket auth fail | close 4401 | limiter count | leaving the socket open |
| Boot-counter write failure | RAM counter plus status reason | — | reusing an old counter silently |

## 13. RED / GREEN Behavioral Contract

Verification order within each task is RED, then GREEN.

| Area | RED (must fail before implementation, then be prevented) | GREEN |
|---|---|---|
| Firmware | **RED-001:** NaN reading serialized as 0/NaN; unsynced payload with a `timestamp` key; `rssi:31` emitted. | **GREEN-001:** firmware goldens equal the serializer output and pass `protocol` schema tests; both PlatformIO builds pass. |
| Firmware | **RED-002:** power cut between write and verify, or a corrupt slot, gives a counter ≤ the previous one. Outbox drops an un-acked sample. Backoff exceeds its cap. | **GREEN-002:** counter strictly increases across simulated boots; outbox FIFO with ack; backoff bounded and resets. |
| Rules API | **RED-003:** `gt` rule with recovery threshold 31 > 30 is accepted; PUT with a stale version overwrites. | **GREEN-003:** valid POST → 201, matches OpenAPI; GET reflects it; DELETE → 204. |
| Engine | **RED-004:** 59 min above 30 fires; a 240 s gap inside the window still fires; stale data resolves a firing alert; 29 resolves; sensor_error counts toward recovery. | **GREEN-004:** 60 min > 30 fires exactly once (also after a restart recompute); 10 min < 28 resolves; one `data_stale` per event. |
| Telegram | **RED-005:** token appears in logs on a network error; 429 retried before `retry_after`. | **GREEN-005:** a fake Telegram server receives exactly one fired and one resolved message, with Vietnamese text and Asia/Ho_Chi_Minh time. |
| Edge | **RED-006:** `/api/v1/devices` reachable without a token after the stream exemption; a disallowed origin gets CORS headers; a spoofed `CF-Connecting-IP` from an untrusted peer evades the limiter. | **GREEN-006:** allowed-origin preflight → 204; 11th failure → 429; `WEB_DIR` serves `index.html` with SPA fallback. |
| Realtime | **RED-007:** no auth within 5 s keeps the socket open; a slow client blocks ingest; an out-of-order message broadcasts a measurement. | **GREEN-007:** `hello` then `measurement` with `seq+1` after ingest; a liveness transition is broadcast. |
| App core | **RED-008:** `sensor_error` rendered as "0"; a 401 leaves a blank screen; overflow at text scale 2.0. | **GREEN-008:** error chip, redirect to Settings, no overflow; build gates pass. |
| App realtime | **RED-009:** an older `(boot, seq)` overwrites a newer reading; a `seq` gap does not reload. | **GREEN-009:** the merge keeps the newest; exactly one debounced reload. |
| App rules | **RED-010:** the form accepts a recovery threshold on the wrong side; a 409 is silently lost. | **GREEN-010:** create/edit/delete against a fake API, and against the real backend in an integration test. |

## 14. Performance Contract

N/A — no numeric performance target in Phase 2. Bounded behaviours (ring sizes, client buffers, limits) are covered by RED-007 and RED-002.

## 15. Compatibility

- Additive only. Phase 1 endpoints, schemas and ingest behaviour are unchanged, apart from the extra `IngestResult` field and the optional hook.
- Migrations 00003 and 00004 are reversible (goose down).
- Wire protocol v1 is unchanged. New fixtures are additive.

## 16. Security and Permissions

- The static token reaches the public internet only through the HTTPS Cloudflare Tunnel (D-017). The failed-auth limiter applies (D-018). The token must be long and random, which the operator ensures.
- Plain HTTP and WebSocket are accepted on the LAN only (D-013, P1/D-009). MQTT is never published.
- Telegram credentials are server-side only. The app never receives them; `/system` exposes only a boolean.
- The browser token is session-scoped by default (D-014).
- Accepted risks:
  - RISK-001: plaintext LAN traffic;
  - RISK-002: on web, a remembered token is readable by script injection.

## 17. Protected Configuration / Environment Actions

All are user-owned. Agents do not read or write these files.

### UO-01 — `.env.example` (repository root), placeholders
- Location: append at the end.
- Content:
  ```
  # Phase 2
  BACKEND_BIND_ADDR=127.0.0.1
  TELEGRAM_BOT_TOKEN=
  TELEGRAM_CHAT_ID=
  CORS_ALLOWED_ORIGINS=
  TRUSTED_PROXY_CIDRS=
  WEB_DIR=/srv/web
  ```
- Scope: documentation of the variables.
- Reason: REQ-008 and REQ-010.
- Verification blocked: NO.

### UO-02 — `.env` (operator)
- Content:
  - `TELEGRAM_BOT_TOKEN=<SET_BY_USER>` and `TELEGRAM_CHAT_ID=<SET_BY_USER>`;
  - `BACKEND_BIND_ADDR=<LAN IP or 0.0.0.0>`;
  - `CORS_ALLOWED_ORIGINS=http://localhost:5000` (Flutter web dev server only);
  - `TRUSTED_PROXY_CIDRS=<CIDR of the cloudflared connector as seen by the backend>`.
- Reason: D-004, D-009, D-017 and D-018.
- Verification blocked: the live Telegram check (AC-009b) only.

### UO-03 — `infrastructure/docker-compose.yml`, `backend` service
- Pass through the environment variables above, for example `TELEGRAM_BOT_TOKEN: ${TELEGRAM_BOT_TOKEN:-}` and the same for the others, plus `WEB_DIR: /srv/web`.
- Change the published port to `${BACKEND_BIND_ADDR:-127.0.0.1}:8080:8080`.
- Mount the web build read-only: `../app/build/web:/srv/web:ro`.
- Ensure the backend network allows outbound HTTPS to `api.telegram.org`.
- Reason: D-009, D-017 and REQ-008/010.
- Validation:
  ```
  docker compose -f infrastructure/docker-compose.yml --env-file .env config -q
  docker compose -f infrastructure/docker-compose.yml --env-file .env up -d --build --wait
  ```
- Verification blocked: the full-stack E2E only (AC-019).

### UO-04 — Cloudflare Tunnel (outside the repository)
- Route the public hostname to `http://<backend host>:8080`.
- Do not route port 1883.
- Reason: D-017.
- Verification blocked: NO (verified locally without the tunnel).

### UO-05 — `firmware/devices/drybox/include/secrets.h`
- Copy from `secrets.example.h` and fill in the Wi-Fi SSID and password, broker host (LAN IP of the server), port 1883, and the MQTT username `drybox-001` with the password from `secrets/nodes/drybox-001.env` (created by `provision-node.sh drybox-001`).
- Reason: D-015.
- Verification blocked: hardware-in-loop only (AC-004).

## 18. Rollout / Rollback

Rollout:
1. Apply migrations with `server migrate up`.
2. Deploy the backend.
3. Build the web app (`flutter build web`) into `app/build/web`.
4. Apply UO-01..03.
5. Provision `drybox-001`.
6. Flash the firmware.
7. Install the apps.
8. Configure the tunnel (UO-04).

Rollback:
- Run `server migrate down` twice (removes the seeded rule and the alert tables), then redeploy the previous image. Phase 1 data is untouched.
- The firmware can be reflashed. The app is independent.

## 19. Acceptance Criteria

- AC-001 (REQ-001): `pio run -e drybox_esp8266 -e drybox_esp32` succeeds without `secrets.h`, and `pio test -e native` passes.
- AC-002 (REQ-002): firmware goldens under `protocol/fixtures/valid/` pass `cd protocol && go test ./...`, and the native tests prove the serializer emits them byte-for-byte (canonical JSON).
- AC-003 (REQ-003, REQ-004): native tests cover boot-counter fault injection, the outbox, backoff, the quality mapping, RSSI and uptime clamping.
- AC-004 (REQ-001..004, hardware): the user runs the hardware checklist in `firmware/README.md`. Until then the status is `BLOCKED_HARDWARE`, and it is reported, not claimed.
- AC-005 (REQ-005): the integration test proves `LatestAdvanced` is set for newer data and empty for duplicate or older data, and that the hook is called only after commit.
- AC-006 (REQ-006): rules CRUD integration tests, validation (RED-003), 409, seeded rule present after `migrate up` and removed after down; responses validated against OpenAPI.
- AC-007 (REQ-007): engine table tests with a fake clock prove RED-004/GREEN-004. An integration test proves fire-once across an engine restart.
- AC-008 (REQ-008): a fake Telegram server proves RED-005/GREEN-005, the retry schedule and the `not_configured` behaviour.
- AC-009 (REQ-008, live): with UO-02 applied, `POST /api/v1/notifications/telegram/test` delivers to the user's chat. The user confirms. Pending until then.
- AC-010 (REQ-009): series buckets (min/max/avg/count/error_count), metrics, system, and alerts list/ack, all validated against OpenAPI.
- AC-011 (REQ-010): CORS, limiter, trusted proxy and static-serving tests prove RED-006/GREEN-006.
- AC-012 (REQ-011): WebSocket tests prove RED-007/GREEN-007. `go test -race` passes for `internal/realtime` and `internal/alerting`.
- AC-013 (REQ-012): `flutter analyze` reports 0 issues. Unit and widget tests pass. `flutter build web`, `flutter build macos --debug` and `flutter build ios --simulator --no-codesign` succeed. `flutter build apk --debug` is attempted and its result reported (non-blocking if the Android toolchain is broken).
- AC-014 (REQ-013, REQ-016): widget tests for every quality and liveness state, text scale 2.0 and 360 px with no overflow, tap-target and label guidelines.
- AC-015 (REQ-014): unit tests for merge, gap detection, backoff and lifecycle. Widget tests with a fake realtime source.
- AC-016 (REQ-015): widget tests for the form and conflict handling.
- AC-017 (REQ-014, REQ-015, live backend): an app integration test on macOS runs against the local stack plus the simulator. It shows live updates and creates, edits and deletes a rule.
- AC-018 (localization): every user-visible string comes from the ARB files, and a widget test renders `vi` and `en`.
- AC-019 (end-to-end): with UO-03 applied, run the simulator with humidity held above the threshold and a short-duration test rule. The alert appears through the API and WebSocket, and Telegram (fake or real) receives it. Run by the coordinator, or reported as pending UO-03.
- AC-020 (docs): `protocol/realtime.md` exists; ADRs 0009 (alert rules and engine), 0010 (realtime), 0011 (public exposure and edge security) exist; `firmware/README.md` and `app/README.md` exist; `infrastructure/README.md` covers Phase 2 operation.

## 20. Requirement Traceability

| Requirement | AC | RED / GREEN | Task |
|---|---|---|---|
| REQ-001..004 | AC-001..004 | RED/GREEN-001, 002 | T09, T10 |
| REQ-005, 006, 009 | AC-005, 006, 010 | RED/GREEN-003 | T06 |
| REQ-007, 008 | AC-007, 008, 009 | RED/GREEN-004, 005 | T07 |
| REQ-010, 011 | AC-011, 012, 019 | RED/GREEN-006, 007 | T08 |
| REQ-012, 013, 016 | AC-013, 014, 018 | RED/GREEN-008 | T11 |
| REQ-014 | AC-015, 017 | RED/GREEN-009 | T12 |
| REQ-015 | AC-016, 017 | RED/GREEN-010 | T13 |
| docs | AC-020 | — | T06, T07, T08, T09, T10, T11 |

## 21. Completion Gate

- [x] no unresolved material question
- [x] no silent assumption (coordinator choices are listed as C-*)
- [x] requirements/contracts are unambiguous
- [x] edge/failure semantics defined
- [x] RED/GREEN expected outcomes independently derived
- [x] acceptance criteria complete
- [x] traceability complete
- [x] protected configuration contents were not read
- [x] required external actions fully specified

## 22. Change Log

| Revision | Change | Reason |
|---|---|---|
| r1 | Initial specification | Phase 2 planning |
| r2 | REQ-003 recovery rules (+2 and write-both on an invalid slot) | T09 executor found the r1 rule could repeat a counter after corruption of the newest slot |
