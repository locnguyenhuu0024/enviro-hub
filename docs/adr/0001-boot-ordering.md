# 0001 Order latest measurements across reboots

## Context

Node clocks may be unsynced and delivery may be out of order.

## Decision

Persist a uint32 boot counter in flash and increment it at boot. Compare the boot counter and sequence lexicographically. Log counter regressions and retain their history while withholding latest updates until an operator runs the node reset-epoch command.

## Consequences

Clock time does not determine latest ordering. Recovering a reset counter requires an operator action.
