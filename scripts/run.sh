#!/usr/bin/env bash
# Roda o Tossbox direto da pasta do projeto (sem instalar).
# Runs Tossbox from the source tree (no install).
set -euo pipefail
cd "$(dirname "$0")/.."
[ -x dist/tossboxd ] || make build
export TOSSBOX_DAEMON="$PWD/dist/tossboxd"
export PYTHONPATH="$PWD/ui${PYTHONPATH:+:$PYTHONPATH}"
exec python3 -m tossbox "$@"
