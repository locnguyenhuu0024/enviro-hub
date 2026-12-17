# MQTT v1 topics

Nodes publish under `env/v1/nodes/{node_id}/`. The backend subscribes to `env/v1/nodes/+/+` at QoS 1.

| Suffix | Publisher QoS | Retained |
|---|---:|---|
| telemetry | 1 | No |
| heartbeat | 0 | No |
| status | 1 | Yes |
| metadata | 1 | Yes |

The last will publishes `state: offline` on the status topic at QoS 1 with retain enabled. Each node uses its own credentials and publishes within its own namespace. The backend service reads all node topics. The topic node ID must match the payload and identify a known, enabled node.

Reserved suffixes are `config/set`, `config/reported`, `commands`, `commands/ack`, and `events`. They have no v1 payload schemas and the backend ignores them.

## Ingest rules

- Reject payloads over 8 KiB before JSON parsing. The broker caps packets at 16 KiB.
- Validate JSON against the schema for the topic suffix. A synced timestamp must use UTC with a trailing Z and may be at most five minutes ahead of server time. An unsynced payload omits its timestamp.
- Each metric key must exist in the registry. Its unit must match the canonical unit and its non-null value must match the registry data type. Unit conversion is unavailable in v1. Reject NaN, infinity, duplicate sensor ID and metric type pairs, and telemetry metrics using the reserved sensor ID `_node`.
- Reject the entire telemetry message for any invalid item, count the rejection by reason, and log the reason.
