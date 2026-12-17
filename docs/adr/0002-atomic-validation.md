# 0002 Reject invalid telemetry atomically

## Context

Telemetry groups several metrics in one message.

## Decision

Reject the whole message for any invalid metric. Use canonical ASCII units, with no unit conversion. Check the 8 KiB payload limit before parsing and set the broker packet cap to 16 KiB.

## Consequences

Log and count rejection reasons. Invalid messages write no rows.
