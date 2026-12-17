#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
source "$(dirname -- "${BASH_SOURCE[0]}")/lib.sh"

validate_node "$@"
node_id=$1
compose exec -T --user mosquitto mosquitto sh -ec '
  passwd=/mosquitto/secrets/passwd
  test -r "$passwd"
  if grep -q "^$1:" "$passwd"; then
    mosquitto_passwd -D "$passwd" "$1"
  fi
' sh "$node_id"
reload_broker
compose exec -T backend /app/server node disable "$node_id"
rm -f -- "$NODE_DIR/$node_id.env"
printf 'Revoked %s\n' "$node_id"
