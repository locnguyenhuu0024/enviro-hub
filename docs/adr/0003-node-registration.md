# 0003 Pre-provision nodes

## Context

Node identities need operator-controlled MQTT credentials.

## Decision

Provision nodes and credentials through the operator workflow using the backend CLI and MQTT broker. Auto-create sensors of known enabled nodes from metadata or first telemetry.

## Consequences

Provisioning is explicit for nodes. Sensors can appear as data arrives.
