#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
source "$(dirname -- "${BASH_SOURCE[0]}")/lib.sh"

start_test
for id in sim-001 sim-002 sim-003; do
  bash infrastructure/scripts/provision-node.sh "$id"
done

compose --profile sim run --build --rm --no-deps simulator \
  --broker tcp://mosquitto:1883 --nodes 3 --prefix sim- --interval 2s --cred-dir /creds --duration 30s

assert_latest() {
  local id response
  for id in sim-001 sim-002 sim-003; do
    response=$(printf 'header = "Authorization: Bearer %s"\n' "$API_TOKEN" |
      curl --config - --fail --silent --show-error --max-time 5 \
        "http://127.0.0.1:8080/api/v1/devices/$id/latest")
    printf '%s\n' "$response" | grep -Eq '"items"[[:space:]]*:[[:space:]]*\[[[:space:]]*\{' ||
      die "No latest measurements for $id."
  done
}

wait_for_backend() {
  local backend status attempt
  backend=$(compose ps --all --quiet backend)
  for attempt in {1..60}; do
    status=$(docker inspect --format '{{.State.Health.Status}}' "$backend")
    if [[ $status == healthy ]]; then
      return 0
    fi
    sleep 2
  done
  die "Backend did not become healthy after restart."
}

assert_latest
compose restart postgres mosquitto backend
wait_for_backend
assert_latest

dump=$(bash infrastructure/scripts/backup.sh)
bash infrastructure/scripts/test-restore.sh "$dump"
printf 'End-to-end checks passed.\n'
