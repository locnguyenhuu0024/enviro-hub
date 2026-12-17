# 0008 Keep raw measurements

## Context

Phase 1 needs measurement history and bounded ingest-key retention.

## Decision

Retain raw measurements indefinitely and prune ingest keys older than seven days. Store unsynced measured_at as null and use received_at for history positioning.

## Consequences

Raw storage grows with ingestion. Deduplication keys expire after the retention window.
