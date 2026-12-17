# 0004 Authenticate REST with a static bearer token

## Context

Phase 1 needs authenticated API access before a user model exists.

## Decision

Use the operator-supplied API_TOKEN for API authentication. Defer JWT and a user model to Phase 2.

## Consequences

Operators manage the token. Health and readiness endpoints remain unauthenticated.
