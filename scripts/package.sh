#!/usr/bin/env bash
# Monta o pacote tar.gz: binário estático + interface Python + ícones + instalador.
# Builds the tarball: static binary + Python UI + icons + installer.
set -euo pipefail
cd "$(dirname "$0")/.."
VERSAO="${1:-$(cat VERSION)}"
ARCH="${ARCH:-amd64}"
NOME="tossbox-$VERSAO-linux-$ARCH"
. scripts/env.sh
mkdir -p dist
GOARCH="$ARCH" go build -ldflags '-s -w' -o "dist/$ARCH/tossboxd" ./cmd/tossboxd
STAGE="dist/stage/$NOME"
rm -rf dist/stage
mkdir -p "$STAGE/bin" "$STAGE/icons"
cp "dist/$ARCH/tossboxd" "$STAGE/bin/"
cp -r ui/tossbox "$STAGE/ui"
mkdir -p "$STAGE/ui.tmp" && mv "$STAGE/ui" "$STAGE/ui.tmp/tossbox" && mv "$STAGE/ui.tmp" "$STAGE/ui"
find "$STAGE/ui" -name __pycache__ -prune -exec rm -rf {} +
for t in brand/icons/*/; do
    t="$(basename "$t")"
    mkdir -p "$STAGE/icons/$t"
    cp brand/icons/"$t"/*.png "$STAGE/icons/$t/"
    cp brand/icons/"$t"/*.svg "$STAGE/icons/$t/" 2>/dev/null || true
done
cp packaging/install.sh packaging/tossbox.desktop LICENSE README.md README.en.md CHANGELOG.md CHANGELOG.en.md "$STAGE/"
tar -C dist/stage -czf "dist/$NOME.tar.gz" "$NOME"
rm -rf dist/stage
( cd dist && sha256sum "$NOME.tar.gz" > "$NOME.tar.gz.sha256" )
echo "dist/$NOME.tar.gz"
