#!/usr/bin/env bash
set +x
set -euo pipefail
source "$(dirname -- "${BASH_SOURCE[0]}")/../../infrastructure/scripts/lib.sh"

start_test
for id in sim-001 sim-002 sim-003; do
  bash infrastructure/scripts/provision-node.sh "$id"
done

simulator_name="envirohub-dashboard-simulator-$$"
cleanup_dashboard() {
  local status=$?
  docker stop "$simulator_name" >/dev/null 2>&1 || true
  finish_test || return $?
  return "$status"
}
trap cleanup_dashboard EXIT

compose --profile sim build simulator
compose --profile sim run --rm --name "$simulator_name" --no-deps simulator \
  --broker tcp://mosquitto:1883 --nodes 3 --prefix sim- --interval 2s \
  --cred-dir /creds --duration 10m &

(
  cd app
  export ENVIROHUB_TEST_API_TOKEN="$API_TOKEN"
  flutter test integration_test -d macos
)
