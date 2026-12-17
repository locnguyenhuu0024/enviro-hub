# 0005 Defer MQTT TLS

## Context

Phase 1 MQTT access is limited to LAN and Tailscale.

## Decision

Run MQTT without TLS in Phase 1 and prepare a commented listener 8883 block.

## Consequences

Plaintext LAN credential exposure is an accepted risk.
