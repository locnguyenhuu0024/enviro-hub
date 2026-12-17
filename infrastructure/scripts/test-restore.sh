#!/usr/bin/env bash
set -euo pipefail
export MSYS_NO_PATHCONV=1
source "$(dirname -- "${BASH_SOURCE[0]}")/lib.sh"

[[ $# -le 1 ]] || die "Usage: test-restore.sh [dump filename]"
dump=${1:-}
if [[ -z $dump ]]; then
  dump=$(compose exec -T postgres sh -ec '
    for file in /backups/envirohub-*.dump; do
      [ -f "$file" ] && latest="$file"
    done
    [ -n "${latest:-}" ] && basename "$latest"
  ')
fi
[[ $dump =~ ^envirohub-[0-9]{8}T[0-9]{6}Z\.dump$ ]] || die "Expected an envirohub backup filename."

compose exec -T postgres sh -ec '
  scratch=envirohub_restore_check
  createdb -U envirohub "$scratch"
  trap "dropdb -U envirohub \"$scratch\"" EXIT
  pg_restore -U envirohub -d "$scratch" --no-owner --exit-on-error "/backups/$1"

  snapshot() {
    psql -X -Aqt -v ON_ERROR_STOP=1 -U envirohub -d "$1" -c "
      SELECT (SELECT count(*) FROM nodes),
             (SELECT count(*) FROM sensors),
             (SELECT count(*) FROM measurements),
             (SELECT count(*) FROM latest_measurements),
             (SELECT max(received_at) FROM measurements)"
  }

  source=$(snapshot envirohub)
  restored=$(snapshot "$scratch")
  if [ "$source" != "$restored" ]; then
    echo "Restore row counts or maximum received_at differ from source." >&2
    exit 1
  fi
' sh "$dump"
printf 'Restore verified for %s\n' "$dump"
