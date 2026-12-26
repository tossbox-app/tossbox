#!/usr/bin/env bash
# Instala o Tossbox. Installs Tossbox.
#
# Só para o seu usuário, em ~/.local (sem root) · for your user only (no root):
#   ./install.sh                 instala ou atualiza · install or update
#   ./install.sh --remover       desinstala (mantém ajustes e arquivos) · uninstall
#
# Para todos os usuários (root) · system-wide (root):
#   sudo ./install.sh --prefix /opt/tossbox [--bindir /usr/local/bin] [--sharedir /usr/local/share]
#   sudo ./install.sh --remover --prefix /opt/tossbox
#     PREFIX/bin/tossboxd, PREFIX/ui, PREFIX/icons
#     BINDIR/tossbox (abre o app · opens the app) e BINDIR/tossboxd (link para o núcleo · core link)
#     SHAREDIR/applications/tossbox.desktop e ícones em SHAREDIR/icons/hicolor
set -euo pipefail
AQUI="$(cd "$(dirname "$0")" && pwd)"

remover=0
SISTEMA=0
PREFIX_SIS=""
BINDIR="/usr/local/bin"
SHAREDIR="/usr/local/share"
while [ $# -gt 0 ]; do
    case "$1" in
        --remover|--uninstall) remover=1 ;;
        --prefix) PREFIX_SIS="${2:?--prefix precisa de uma pasta}"; SISTEMA=1; shift ;;
        --prefix=*) PREFIX_SIS="${1#*=}"; SISTEMA=1 ;;
        --bindir) BINDIR="${2:?}"; shift ;;
        --bindir=*) BINDIR="${1#*=}" ;;
        --sharedir) SHAREDIR="${2:?}"; shift ;;
        --sharedir=*) SHAREDIR="${1#*=}" ;;
        -h|--help) sed -n '2,14p' "$0"; exit 0 ;;
        *) echo "opção desconhecida: $1 (veja --help)" >&2; exit 2 ;;
    esac
    shift
done

if [ "$SISTEMA" = 1 ]; then
    case "$PREFIX_SIS" in /*) ;; *) echo "--prefix precisa de um caminho absoluto" >&2; exit 2 ;; esac
    LIB="${PREFIX_SIS%/}"
    BIN="$BINDIR"
    APPS="$SHAREDIR/applications"
    ICONS="$SHAREDIR/icons/hicolor"
    ASSINATURA="instalado por install.sh --prefix"
else
    PREFIX="${PREFIX:-$HOME/.local}"
    LIB="$PREFIX/lib/tossbox"
    BIN="$PREFIX/bin"
    APPS="$PREFIX/share/applications"
    ICONS="$PREFIX/share/icons/hicolor"
    ASSINATURA="instalado por install.sh"
fi

parar_nucleo() {
    # Só o núcleo do próprio usuário (no modo sistema, um núcleo aberto segue
    # com o binário antigo até fechar).
    if [ "$SISTEMA" = 0 ] && [ -d "$LIB/ui" ] && command -v python3 >/dev/null; then
        PYTHONPATH="$LIB/ui" python3 -c "from tossbox import api; api.ControlClient().quit()" 2>/dev/null || true
        sleep 0.5
    fi
}

remover() {
    parar_nucleo
    rm -rf "$LIB"
    rm -f "$BIN/tossbox" "$APPS/tossbox.desktop"
    [ "$SISTEMA" = 0 ] || { [ ! -L "$BIN/tossboxd" ] || rm -f "$BIN/tossboxd"; }
    [ "$SISTEMA" = 1 ] || rm -f "${XDG_CONFIG_HOME:-$HOME/.config}/autostart/tossbox.desktop"
    for s in 16 24 32 48 64 128 256 512; do rm -f "$ICONS/${s}x${s}/apps/tossbox.png"; done
    rm -f "$ICONS/scalable/apps/tossbox.svg"
    command -v update-desktop-database >/dev/null && update-desktop-database -q "$APPS" 2>/dev/null || true
    echo "Tossbox removido de $LIB. Os ajustes de cada usuário ficam em ~/.config/tossbox (apague à mão se quiser)."
}

if [ "$SISTEMA" = 1 ] && [ ! -w "$(dirname "$LIB")" ] && [ "$(id -u)" != 0 ]; then
    echo "Para instalar em $LIB, rode como root: sudo $0 --prefix $LIB" >&2
    exit 1
fi

if [ "$remover" = 1 ]; then
    remover
    exit 0
fi

[ -x "$AQUI/bin/tossboxd" ] || { echo "bin/tossboxd não encontrado em $AQUI" >&2; exit 1; }
parar_nucleo

# Monta numa pasta nova e troca de uma vez.
NOVO="$LIB.novo.$$"
rm -rf "$NOVO"
mkdir -p "$NOVO/bin" "$BIN" "$APPS"
install -m 755 "$AQUI/bin/tossboxd" "$NOVO/bin/tossboxd"
cp -r "$AQUI/ui" "$NOVO/ui"
cp -r "$AQUI/icons" "$NOVO/icons"
for f in LICENSE README.md README.en.md CHANGELOG.md CHANGELOG.en.md; do [ ! -f "$AQUI/$f" ] || cp "$AQUI/$f" "$NOVO/"; done
find "$NOVO/ui" -name __pycache__ -prune -exec rm -rf {} +
if [ "$SISTEMA" = 1 ]; then
    chmod -R u=rwX,go=rX "$NOVO"
    chmod 755 "$NOVO/bin/tossboxd"
    python3 -m compileall -q "$NOVO/ui" >/dev/null 2>&1 || true
fi
VERSAO="$(sed -n 's/^VERSION = "\(.*\)"/\1/p' "$NOVO/ui/tossbox/__init__.py")"
echo "$VERSAO" > "$NOVO/.versao"
rm -rf "$LIB.velho"
[ ! -d "$LIB" ] || mv "$LIB" "$LIB.velho"
mv "$NOVO" "$LIB"
rm -rf "$LIB.velho"

cat > "$BIN/tossbox.novo" <<LAUNCH
#!/bin/sh
# Tossbox $VERSAO ($ASSINATURA)
PYTHONPATH="$LIB/ui\${PYTHONPATH:+:\$PYTHONPATH}" exec python3 -m tossbox "\$@"
LAUNCH
chmod 755 "$BIN/tossbox.novo"
mv -f "$BIN/tossbox.novo" "$BIN/tossbox"
[ "$SISTEMA" = 0 ] || ln -sfn "$LIB/bin/tossboxd" "$BIN/tossboxd"

sed "s|^Exec=tossbox|Exec=$BIN/tossbox|" "$AQUI/tossbox.desktop" > "$APPS/tossbox.desktop"
chmod 644 "$APPS/tossbox.desktop"
for s in 16 24 32 48 64 128 256 512; do
    install -Dm644 "$AQUI/icons/azul/tossbox-azul-$s.png" "$ICONS/${s}x${s}/apps/tossbox.png"
done
install -Dm644 "$AQUI/icons/azul/tossbox-azul.svg" "$ICONS/scalable/apps/tossbox.svg"
command -v update-desktop-database >/dev/null && update-desktop-database -q "$APPS" 2>/dev/null || true
command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q -t "$ICONS" 2>/dev/null || true

echo "Tossbox $VERSAO instalado em $LIB."
echo "Abra pelo menu de aplicativos ou com: $BIN/tossbox"
if ! python3 -c "import PyQt5.QtWidgets" 2>/dev/null; then
    echo
    echo "Atenção: falta o PyQt5. No Ubuntu/Debian: sudo apt install python3-pyqt5"
fi
case ":$PATH:" in *":$BIN:"*) ;; *) echo "Dica: $BIN não está no PATH; use o caminho completo ou o menu." ;; esac
