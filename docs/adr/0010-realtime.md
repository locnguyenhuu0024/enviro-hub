# ADR 0010 - Realtime stream and snapshot

REST provides the initial and recovery snapshot. The WebSocket at
`/api/v1/stream` carries committed changes. The stream authenticates using
the bearer header or the first message so browser clients can authenticate
without putting the token in the URL. Each server process has a random
epoch and a single broadcast sequence. Clients refresh the snapshot on
reconnect or when they detect a gap.

D-021 adds application-level ping and pong because browsers cannot observe
WebSocket control frames. The server queues each pong for the authenticated
sender with the current broadcast sequence, allowing clients to detect
silence and gaps even when the stream is quiet.

The ingest callback queues only series whose latest row advanced. The
measurement worker coalesces pending updates and reads the current latest
row. The alert engine broadcasts committed transitions and a periodic
watcher computes liveness with the REST thresholds. Slow connections have
bounded queues and are disconnected so ingest and alert processing can
continue. See [the realtime protocol](../../protocol/realtime.md).

