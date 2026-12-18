# Realtime stream (v1)

Connect to `GET /api/v1/stream` with WebSocket. Use `wss://` on the
public HTTPS hostname. The path is exact. If present, the Origin must
match the request's scheme and host or an origin on the server allowlist.
A trusted proxy can supply the scheme via `X-Forwarded-Proto`. A rejected
origin receives HTTP 403.

Send the bearer header on clients that support it. Otherwise send
`{"type":"auth","token":"<SET_BY_USER>"}` as the first text message
within five seconds. Keep the token out of the URL. An invalid or missing
credential closes the upgraded connection with 4401. An IP locked after
10 failures in a 10-minute window receives 4429 after upgrade, or HTTP 429
with `Retry-After` for HTTP requests. A full server rejects the upgrade
with HTTP 429. The server supports 32 concurrent connections including
those waiting for authentication. The inbound message limit is 4 KiB.

The server sends WebSocket control pings every 25 seconds. Respond with
control pongs. Control pongs and authenticated application messages
refresh the server's 60-second read deadline.

After authentication, clients should send a `{"type":"ping"}` text message
every `heartbeat_sec`. The server queues a `pong` for the sender only.
Malformed JSON and unrecognized application messages are ignored.

Each server text message is an object:

```json
{"v":1,"type":"hello","epoch":"8f83428a99634be6b002233bd7cfca660","seq":42,"ts":"2026-12-17T07:00:00Z","data":{"heartbeat_sec":25}}
```

`epoch` is random per running server process. `seq` is an unsigned
64-bit counter that increases by one per broadcast. `hello` is the first
message after auth and gives the current broadcast sequence as the
connection baseline. `ts` is the server's UTC envelope timestamp.

| Type | Data |
| --- | --- |
| `hello` | `heartbeat_sec` |
| `pong` | Empty object. Carries the current broadcast sequence without advancing it. Any broadcast for this client through that sequence precedes the pong. |
| `measurement` | A REST latest item plus `node_id` and `effective_at`. Emitted for series whose latest row advanced. `effective_at` uses measured time when present and receipt time otherwise. |
| `liveness` | `node_id`, `state`, `last_seen_at` (nullable). The server checks for state changes every 10 seconds. |
| `alert` | `transition` (`fired`, `resolved`, `data_stale`, `acked`) and the REST `event` object. Use its revision to keep the latest event. |
| `alert_state` | `rule_id`, `sensor_id`, `state`, `since`. |
| `rule` | `change` (`created`, `updated`, `deleted`), `rule_id`, `version`. Deletes carry the version before removal. |
| `resync_required` | Empty object. Reload the snapshot. |

Each connection has a queue of 256 outbound messages and a 10-second
write deadline. If it falls behind, the server attempts to send
`resync_required` and closes with 4008 when the transport permits it.
Producers continue independently. Pending measurement updates can
coalesce or be dropped under load. REST supplies the authoritative snapshot.

## Snapshot and merge

1. On every connection, authenticate and wait for `hello`.
2. Record its epoch and sequence, then buffer live messages while reloading
   the REST snapshot.
3. Apply the buffered messages in sequence. Merge measurements by
   `(node_id, sensor_id, metric)`. Keep the newer `(boot_counter, sequence)`
   pair and fall back to `received_at` when ordering fields are unavailable.
4. Schedule one debounced snapshot reload on an epoch change, a sequence gap
   or `resync_required`. A `pong.seq` greater than the last seen sequence
   indicates a gap. Every server message, including `pong`, resets the client
   silence timer. Reconnect on closure or after more than twice
   `heartbeat_sec` of silence and load a fresh snapshot.
5. Append raw points to a live chart whose range ends at the present time.
   Refresh bucketed series every five minutes.

Mobile clients close the stream after 30 seconds paused and reconnect on
resume. Web clients close after 60 seconds with the tab hidden. macOS
clients stay connected.

