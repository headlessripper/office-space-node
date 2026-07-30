#!/usr/bin/env bash
# run.sh - launch the Office Space Node, loading settings from .env if present.
#
#   ./run.sh                  # uses .env + defaults
#   ./run.sh --mode branch …  # extra flags are passed straight through
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ -f "$DIR/.env" ]; then
  echo "[run] loading $DIR/.env"
  set -a
  # shellcheck disable=SC1091
  . "$DIR/.env"
  set +a
else
  echo "[run] no .env found - relying on flags/defaults (copy .env.example → .env to configure)"
fi

chmod +x "$DIR/office-space-node" 2>/dev/null || true
exec "$DIR/office-space-node" "$@"
