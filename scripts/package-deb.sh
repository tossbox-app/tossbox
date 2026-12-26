#!/usr/bin/env bash
# Pacote .deb (opcional). Precisa de dpkg-deb. Instala em /usr.
# Optional .deb package (needs dpkg-deb). Installs to /usr.
set -euo pipefail
cd "$(dirname "$0")/.."
VERSAO="${1:-$(cat VERSION)}"
DEBVER="$(echo "$VERSAO" | sed 's/-alpha/~alpha/; s/-beta/~beta/')"
ARCH="${ARCH:-amd64}"
command -v dpkg-deb >/dev/null || { echo "dpkg-deb não encontrado" >&2; exit 1; }
. scripts/env.sh
GOARCH="$ARCH" go build -ldflags '-s -w' -o "dist/$ARCH/tossboxd" ./cmd/tossboxd
R="dist/deb/tossbox_${DEBVER}_$ARCH"
rm -rf dist/deb
mkdir -p "$R/DEBIAN" "$R/usr/lib/tossbox/bin" "$R/usr/bin" "$R/usr/share/applications" "$R/usr/share/doc/tossbox"
cp "dist/$ARCH/tossboxd" "$R/usr/lib/tossbox/bin/"
mkdir -p "$R/usr/lib/tossbox/ui"
cp -r ui/tossbox "$R/usr/lib/tossbox/ui/tossbox"
find "$R/usr/lib/tossbox/ui" -name __pycache__ -prune -exec rm -rf {} +
for t in brand/icons/*/; do
    t="$(basename "$t")"
    mkdir -p "$R/usr/lib/tossbox/icons/$t"
    cp brand/icons/"$t"/*.png "$R/usr/lib/tossbox/icons/$t/"
done
for s in 16 24 32 48 64 128 256 512; do
    mkdir -p "$R/usr/share/icons/hicolor/${s}x${s}/apps"
    cp "brand/icons/azul/tossbox-azul-$s.png" "$R/usr/share/icons/hicolor/${s}x${s}/apps/tossbox.png"
done
cat > "$R/usr/bin/tossbox" <<'LAUNCH'
#!/bin/sh
PYTHONPATH="/usr/lib/tossbox/ui${PYTHONPATH:+:$PYTHONPATH}" exec python3 -m tossbox "$@"
LAUNCH
chmod 755 "$R/usr/bin/tossbox"
cp packaging/tossbox.desktop "$R/usr/share/applications/"
cp LICENSE "$R/usr/share/doc/tossbox/copyright"
SIZE="$(du -sk "$R/usr" | cut -f1)"
cat > "$R/DEBIAN/control" <<CTRL
Package: tossbox
Version: $DEBVER
Architecture: $ARCH
Maintainer: Tossbox <noreply@example.com>
Installed-Size: $SIZE
Depends: python3, python3-pyqt5
Section: net
Priority: optional
Homepage: https://github.com/tossbox-app/tossbox
Description: envie arquivos para aparelhos por perto (compatível com o LocalSend)
 Tossbox envia e recebe arquivos, pastas, textos e links na rede local,
 falando o protocolo aberto do LocalSend.
CTRL
dpkg-deb --root-owner-group --build "$R" "dist/tossbox_${DEBVER}_$ARCH.deb" >/dev/null
rm -rf dist/deb
echo "dist/tossbox_${DEBVER}_$ARCH.deb"
