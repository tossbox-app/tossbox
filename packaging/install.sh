#!/usr/bin/env bash
# Instala o Tossbox só para o seu usuário, em ~/.local (sem root).
# Installs Tossbox for your user only, in ~/.local (no root).
#
#   ./install.sh            instala ou atualiza · install or update
#   ./install.sh --remover  desinstala (mantém ajustes e arquivos) · uninstall
set -euo pipefail
AQUI="$(cd "$(dirname "$0")" && pwd)"
PREFIX="${PREFIX:-$HOME/.local}"
LIB="$PREFIX/lib/tossbox"
BIN="$PREFIX/bin"
APPS="$PREFIX/share/applications"
ICONS="$PREFIX/share/icons/hicolor"

remover() {
    if [ -S "${XDG_RUNTIME_DIR:-/tmp}/tossbox/control.sock" ] && command -v python3 >/dev/null; then
        PYTHONPATH="$LIB/ui" python3 -c "from tossbox import api; api.ControlClient().quit()" 2>/dev/null || true
    fi
    rm -rf "$LIB"
    rm -f "$BIN/tossbox" "$APPS/tossbox.desktop"
    rm -f "${XDG_CONFIG_HOME:-$HOME/.config}/autostart/tossbox.desktop"
    for s in 16 24 32 48 64 128 256 512; do rm -f "$ICONS/${s}x${s}/apps/tossbox.png"; done
    rm -f "$ICONS/scalable/apps/tossbox.svg"
    command -v update-desktop-database >/dev/null && update-desktop-database -q "$APPS" 2>/dev/null || true
    echo "Tossbox removido. Seus ajustes ficam em ~/.config/tossbox (apague à mão se quiser)."
}

if [ "${1:-}" = "--remover" ] || [ "${1:-}" = "--uninstall" ]; then
    remover
    exit 0
fi

[ -x "$AQUI/bin/tossboxd" ] || { echo "bin/tossboxd não encontrado em $AQUI" >&2; exit 1; }

# Para o núcleo antigo, se estiver rodando, para trocar o binário.
if [ -d "$LIB/ui" ] && command -v python3 >/dev/null; then
    PYTHONPATH="$LIB/ui" python3 -c "from tossbox import api; api.ControlClient().quit()" 2>/dev/null || true
    sleep 0.5
fi

mkdir -p "$LIB" "$BIN" "$APPS"
rm -rf "$LIB/ui" "$LIB/icons" "$LIB/bin"
mkdir -p "$LIB/bin"
install -m 755 "$AQUI/bin/tossboxd" "$LIB/bin/tossboxd"
cp -r "$AQUI/ui" "$LIB/ui"
find "$LIB/ui" -name __pycache__ -prune -exec rm -rf {} +
cp -r "$AQUI/icons" "$LIB/icons"

cat > "$BIN/tossbox" <<LAUNCH
#!/bin/sh
# Tossbox (instalado por install.sh)
PYTHONPATH="$LIB/ui\${PYTHONPATH:+:\$PYTHONPATH}" exec python3 -m tossbox "\$@"
LAUNCH
chmod 755 "$BIN/tossbox"

sed "s|^Exec=tossbox|Exec=$BIN/tossbox|" "$AQUI/tossbox.desktop" > "$APPS/tossbox.desktop"
for s in 16 24 32 48 64 128 256 512; do
    mkdir -p "$ICONS/${s}x${s}/apps"
    cp "$AQUI/icons/azul/tossbox-azul-$s.png" "$ICONS/${s}x${s}/apps/tossbox.png"
done
mkdir -p "$ICONS/scalable/apps"
cp "$AQUI/icons/azul/tossbox-azul.svg" "$ICONS/scalable/apps/tossbox.svg"
command -v update-desktop-database >/dev/null && update-desktop-database -q "$APPS" 2>/dev/null || true
command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q -t "$ICONS" 2>/dev/null || true

echo "Tossbox instalado em $LIB."
echo "Abra pelo menu de aplicativos ou com: $BIN/tossbox"
if ! python3 -c "import PyQt5.QtWidgets" 2>/dev/null; then
    echo
    echo "Atenção: falta o PyQt5. No Ubuntu/Debian: sudo apt install python3-pyqt5"
fi
case ":$PATH:" in *":$BIN:"*) ;; *) echo "Dica: $BIN não está no PATH; use o caminho completo ou o menu." ;; esac
