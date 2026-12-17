#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
source "$(dirname -- "${BASH_SOURCE[0]}")/lib.sh"

start_test security
bash infrastructure/scripts/provision-node.sh sim-001
bash infrastructure/scripts/provision-node.sh sim-002
node1_password=$(env_value MQTT_PASSWORD "$NODE_DIR/sim-001.env")
node2_password=$(env_value MQTT_PASSWORD "$NODE_DIR/sim-002.env")
fixture_password=$(random_hex)
compose exec -T --user mosquitto mosquitto mosquitto_passwd -b /mosquitto/secrets/passwd svc-security-test "$fixture_password"
reload_broker

node1_topic=env/v1/nodes/sim-001/telemetry
node2_topic=env/v1/nodes/sim-002/telemetry
command_topic=env/v1/nodes/sim-002/commands
marker="security-test-$(random_hex)"

publish() {
  # Retain the unique marker to remove the subscriber startup race.
  compose exec -T mosquitto mosquitto_pub -h 127.0.0.1 -V mqttv311 -q 1 -r "$@"
}

subscribe() {
  compose exec -T mosquitto mosquitto_sub -h 127.0.0.1 -V mqttv311 -q 1 -C 1 -W 5 "$@"
}

await_publish() {
  local attempt
  for attempt in {1..10}; do
    if publish "$@" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  die "Authenticated control publish failed."
}

expect_auth_refused() {
  local output
  if output=$(publish "$@" 2>&1); then
    return 1
  fi
  # Check the CONNACK diagnostic so a transport failure cannot pass.
  [[ $output =~ Connection[[:space:]][Rr]efused:.*([Aa]uthori[sz]ed|[Bb]ad[[:space:]]user) ]]
}

expect_no_delivery() {
  local output code
  if output=$(subscribe "$@" 2>/dev/null); then
    die "Unexpected delivery on a forbidden MQTT path."
  else
    code=$?
  fi
  [[ $code == 27 && -z $output ]] || die "MQTT subscriber failed outside the delivery timeout."
}

await_publish -u sim-001 -P "$node1_password" -t "$node1_topic" -m "$marker"
[[ $(subscribe -u svc-backend -P "$MQTT_BACKEND_PASSWORD" -t "$node1_topic") == "$marker" ]] ||
  die "Own-topic telemetry positive control failed."

expect_auth_refused -t "$node1_topic" -m "$marker" || die "Anonymous authentication refusal was not observed."

publish -u sim-001 -P "$node1_password" -t "$node2_topic" -m "$marker"
expect_no_delivery -u svc-backend -P "$MQTT_BACKEND_PASSWORD" -t "$node2_topic"

await_publish -u svc-security-test -P "$fixture_password" -t "$command_topic" -m "$marker"
[[ $(subscribe -u sim-002 -P "$node2_password" -t "$command_topic") == "$marker" ]] ||
  die "Destination node command positive control failed."
expect_no_delivery -u sim-001 -P "$node1_password" -t "$command_topic"

bash infrastructure/scripts/revoke-node.sh sim-002
for attempt in {1..10}; do
  if expect_auth_refused -u sim-002 -P "$node2_password" -t "$node2_topic" -m "$marker"; then
    printf 'MQTT security checks passed.\n'
    exit 0
  fi
  sleep 1
done
die "Revoked node authentication refusal was not observed."
