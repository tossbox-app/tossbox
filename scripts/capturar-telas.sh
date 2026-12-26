#!/usr/bin/env bash
# Capturas da interface (claro e escuro) com aparelhos fictícios.
# Uso: scripts/capturar-telas.sh PASTA_DE_SAIDA [light|dark|ambos]
set -euo pipefail
cd "$(dirname "$0")/.."
OUT="${1:?pasta de saída}"
MODOS="${2:-ambos}"
[ "$MODOS" = "ambos" ] && MODOS="light dark"
export TOSSBOX_DEMO_DIR="${TMPDIR:-/tmp}/tossbox-demo-$UID"
bash scripts/demo.sh --so-aparelhos > /dev/null &
DEMO=$!
trap 'kill $DEMO 2>/dev/null || true' EXIT
sleep 2
for modo in $MODOS; do
    MAIN="$TOSSBOX_DEMO_DIR/principal-$modo"
    rm -rf "$MAIN"; mkdir -p "$MAIN/cfg" "$MAIN/home"
    cat > "$MAIN/cfg/tossbox.toml" <<TOML
[device]
name = "Notebook da Maria"
[receive]
folder = "~/Downloads/Tossbox"
[network]
port = 53400
multicast_port = ${TOSSBOX_DEMO_MCAST:-53399}
TOML
    # O núcleo principal roda com um HOME temporário: "~/Downloads/Tossbox"
    # aparece nas capturas, mas os arquivos de teste não vão para a sua pasta.
    HOME="$MAIN/home" ./dist/tossboxd --config-dir "$MAIN/cfg" --data-dir "$MAIN/data" --runtime-dir "$MAIN/run" \
        > "$MAIN/log" 2>&1 &
    sleep 1
    TOSSBOX_RUNTIME_DIR="$MAIN/run" python3 scripts/capturar_telas.py "$OUT" "$modo"
    sleep 1
done
