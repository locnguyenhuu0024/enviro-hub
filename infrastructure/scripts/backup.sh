#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
source "$(dirname -- "${BASH_SOURCE[0]}")/lib.sh"

dump="envirohub-$(date -u +%Y%m%dT%H%M%SZ).dump"
compose exec -T postgres sh -ec '
  umask 077
  file="/backups/$1"
  tmp=$(mktemp /backups/.dump.XXXXXXXX)
  trap "rm -f -- \"$tmp\"" EXIT
  pg_dump -U envirohub -d envirohub -Fc -f "$tmp"
  ln -- "$tmp" "$file"
' sh "$dump"
printf '%s\n' "$dump"
