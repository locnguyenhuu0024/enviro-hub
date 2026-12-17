#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
source "$(dirname -- "${BASH_SOURCE[0]}")/lib.sh"

validate_node "$@"
node_id=$1
umask 077
mkdir -p -- "$NODE_DIR"
credential="$NODE_DIR/$node_id.env"
[[ ! -e $credential ]] || die "Node credential file already exists."

# Detect an existing registry row before touching broker credentials.
nodes=$(compose exec -T backend /app/server node list)
if cut -f 1 <<< "$nodes" | grep -Fx "$node_id" >/dev/null; then
  die "Node already exists."
fi

password=$(random_hex)
staged=$(mktemp "$NODE_DIR/.${node_id}.XXXXXXXX")
trap 'rm -f -- "$staged"' EXIT
printf 'MQTT_USERNAME=%s\nMQTT_PASSWORD=%s\n' "$node_id" "$password" > "$staged"
chmod 600 "$staged"

compose exec -T --user mosquitto mosquitto mosquitto_passwd -b /mosquitto/secrets/passwd "$node_id" "$password"
if ! reload_broker || ! compose exec -T backend /app/server node add "$node_id"; then
  if ! compose exec -T --user mosquitto mosquitto mosquitto_passwd -D /mosquitto/secrets/passwd "$node_id" ||
     ! reload_broker; then
    die "Provisioning failed and broker credential cleanup needs attention."
  fi
  die "Provisioning failed."
fi
mv -- "$staged" "$credential"
printf 'Provisioned %s\n' "$node_id"
