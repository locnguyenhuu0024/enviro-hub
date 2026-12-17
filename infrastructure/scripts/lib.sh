#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
ENV_FILE=${ENV_FILE:-.env}
NODE_DIR=${NODE_DIR:-secrets/nodes}

die() {
  printf '%s\n' "$*" >&2
  exit 1
}

compose() {
  local -a args=(-p envirohub -f infrastructure/docker-compose.yml --env-file "$ENV_FILE")
  if [[ ${ENVIROHUB_TEST:-0} == 1 ]]; then
    args+=(-f infrastructure/compose.test.yml)
  fi
  docker compose "${args[@]}" "$@"
}

validate_node() {
  [[ $# == 1 && $1 =~ ^[a-z0-9][a-z0-9-]{2,62}$ && $1 != svc-* ]] ||
    die "Expected one valid, non-reserved node ID."
}

reload_broker() {
  compose exec -T --user 0 mosquitto kill -HUP 1
}

random_hex() {
  openssl rand -hex 24
}

env_value() {
  local key=$1 file=$2
  sed -n "s/^$key=//p" "$file"
}

start_test() {
  umask 077
  mkdir -p secrets
  export ENV_FILE=secrets/test.env
  if [[ ! -f $ENV_FILE ]]; then
    local postgres_password mqtt_password api_token
    postgres_password=$(random_hex)
    mqtt_password=$(random_hex)
    api_token=$(random_hex)
    (
      set -o noclobber
      printf 'POSTGRES_PASSWORD=%s\nMQTT_BACKEND_PASSWORD=%s\nAPI_TOKEN=%s\nMQTT_BIND_ADDR=127.0.0.1\nLOG_LEVEL=info\n' \
        "$postgres_password" "$mqtt_password" "$api_token" > "$ENV_FILE"
    )
  fi

  export POSTGRES_PASSWORD MQTT_BACKEND_PASSWORD API_TOKEN
  POSTGRES_PASSWORD=$(env_value POSTGRES_PASSWORD "$ENV_FILE")
  MQTT_BACKEND_PASSWORD=$(env_value MQTT_BACKEND_PASSWORD "$ENV_FILE")
  API_TOKEN=$(env_value API_TOKEN "$ENV_FILE")
  [[ $POSTGRES_PASSWORD =~ ^[0-9a-f]{48}$ && $MQTT_BACKEND_PASSWORD =~ ^[0-9a-f]{48}$ &&
     $API_TOKEN =~ ^[0-9a-f]{48}$ ]] || die "Invalid throwaway credentials in secrets/test.env."
  export MQTT_BIND_ADDR=127.0.0.1 LOG_LEVEL=info

  local existing volumes
  existing=$(ENVIROHUB_TEST=0 compose ps --all --quiet)
  volumes=$(docker volume ls --quiet --filter label=com.docker.compose.project=envirohub)
  [[ -z $existing && -z $volumes ]] || die "Docker project envirohub must be disposable and empty before running tests."

  export ENVIROHUB_TEST=1 TEST_NODE_DIR
  TEST_NODE_DIR=$(mktemp -d secrets/test-nodes.XXXXXXXX)
  NODE_DIR=$TEST_NODE_DIR
  trap finish_test EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  if [[ $# == 1 ]]; then
    export TEST_MQTT_ACL="../$TEST_NODE_DIR/security.acl"
    {
      cat infrastructure/mosquitto/acl
      printf '\nuser svc-security-test\ntopic write env/v1/nodes/sim-002/commands\n'
    } > "$TEST_NODE_DIR/security.acl"
    chmod 644 "$TEST_NODE_DIR/security.acl"
  else
    unset TEST_MQTT_ACL
  fi
  # Overlay paths resolve from infrastructure/, the base Compose file's directory.
  export TEST_NODE_DIR="../$TEST_NODE_DIR"
  compose up -d --build --wait --wait-timeout 120
  # Child scripts run from the repository root and use NODE_DIR for file writes.
  export NODE_DIR
}

finish_test() {
  local status=$?
  if [[ ${KEEP_STACK:-0} != 1 ]]; then
    if compose down -v; then
      rm -f -- "$NODE_DIR"/sim-00{1,2,3}.env "$NODE_DIR/security.acl"
      rmdir -- "$NODE_DIR" || status=1
    else
      status=1
    fi
  else
    printf 'Kept project envirohub and test credentials in %s\n' "$NODE_DIR" >&2
  fi
  return "$status"
}
