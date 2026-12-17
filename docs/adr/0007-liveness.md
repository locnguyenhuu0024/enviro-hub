# 0007 Derive node liveness from activity

## Context

Telemetry, heartbeats and status report node availability.

## Decision

Mark nodes stale after three sample intervals and offline after ten intervals. A newer offline status or offline last will marks the node offline immediately.

## Consequences

Liveness follows the reported sample interval and observed activity.
