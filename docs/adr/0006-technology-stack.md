# 0006 Use the approved Phase 1 stack

## Context

The protocol, backend and simulator share contracts in a Go workspace.

## Decision

Use Go net/http and log/slog, Paho MQTT 3.1.1, pgx/v5 with pgxpool, goose/v3 with embedded SQL, jsonschema/v6 and testcontainers-go. Use PostgreSQL 17 and Mosquitto 2.0 with password-file authentication and ACLs.

## Consequences

The workspace contains protocol, backend and simulator modules. The simulator does not import backend internals. A one-shot migrate service runs migrations before the server starts.
