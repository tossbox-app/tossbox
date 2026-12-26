#!/usr/bin/env bash
# Demonstração: sobe alguns aparelhos fictícios (instâncias do tossboxd) numa
# porta multicast própria e abre o Tossbox ao lado deles. Útil para testar a
# interface e tirar capturas de tela sem dados pessoais.
# Demo: starts a few fictional devices (tossboxd instances) on a private
# multicast port, then opens Tossbox next to them.
#
# Uso: scripts/demo.sh            (abre a interface)
#      scripts/demo.sh --so-aparelhos   (só os aparelhos; Ctrl+C encerra)
set -euo pipefail
cd "$(dirname "$0")/.."
[ -x dist/tossboxd ] || make build >/dev/null
BIN="$PWD/dist/tossboxd"
BASE="${TOSSBOX_DEMO_DIR:-${TMPDIR:-/tmp}/tossbox-demo-$UID}"
MPORT="${TOSSBOX_DEMO_MCAST:-53399}"
rm -rf "$BASE"
mkdir -p "$BASE"
PIDS=()
cleanup() { for p in "${PIDS[@]}"; do kill "$p" 2>/dev/null || true; done; }
trap cleanup EXIT INT TERM

aparelho() { # nome tipo modelo porta
    local dir="$BASE/$4"
    mkdir -p "$dir/cfg" "$dir/run" "$dir/recv"
    cat > "$dir/cfg/tossbox.toml" <<TOML
[device]
name = "$1"
type = "$2"
model = "$3"
[receive]
folder = "$dir/recv"
auto_accept = true
[network]
port = $4
multicast_port = $MPORT
TOML
    "$BIN" --config-dir "$dir/cfg" --data-dir "$dir/data" --runtime-dir "$dir/run" >"$dir/log" 2>&1 &
    PIDS+=($!)
}

aparelho "Celular do João" mobile "Android" 53401
aparelho "Computador do escritório" desktop "Windows" 53402
aparelho "Tablet da Ana" mobile "Tablet" 53403
aparelho "Servidor de casa" server "Linux" 53404

if [ "${1:-}" = "--so-aparelhos" ]; then
    echo "Aparelhos de demonstração rodando (multicast $MPORT). Ctrl+C encerra."
    wait
    exit 0
fi

MAIN="$BASE/principal"
mkdir -p "$MAIN/cfg" "$MAIN/recv"
cat > "$MAIN/cfg/tossbox.toml" <<TOML
[device]
name = "Notebook da Maria"
[receive]
folder = "$MAIN/recv"
[network]
port = 53400
multicast_port = $MPORT
TOML
export TOSSBOX_CONFIG_DIR="$MAIN/cfg" TOSSBOX_DATA_DIR="$MAIN/data" TOSSBOX_RUNTIME_DIR="$MAIN/run"
export TOSSBOX_DAEMON="$BIN" PYTHONPATH="$PWD/ui"
python3 -m tossbox "$@"
TOSSBOX_RUNTIME_DIR="$MAIN/run" python3 -c "import sys; sys.path.insert(0,'ui'); from tossbox import api; api.ControlClient().quit()" || true
