#!/usr/bin/env bash
# Monta o pacote do servidor: binário estático + unidade systemd + modelos + instalador.
# Builds the server package: static binary + systemd unit + templates + installer.
set -euo pipefail
cd "$(dirname "$0")/.."
VERSAO="${1:-$(cat VERSION)}"
. scripts/env.sh
for ARCH in ${ARCHS:-amd64 arm64}; do
    NOME="tossbox-server-$VERSAO-linux-$ARCH"
    STAGE="dist/stage/$NOME"
    rm -rf "$STAGE"; mkdir -p "$STAGE"
    CGO_ENABLED=0 GOARCH="$ARCH" go build -trimpath -ldflags '-s -w' -o "$STAGE/tossbox-server" ./cmd/tossbox-server
    cp deploy/install.sh deploy/tossbox-server.service deploy/server.toml.example deploy/turnserver.conf.example \
       deploy/README.md deploy/README.en.md LICENSE "$STAGE/"
    tar -C dist/stage -czf "dist/$NOME.tar.gz" "$NOME"
    ( cd dist && sha256sum "$NOME.tar.gz" > "$NOME.tar.gz.sha256" )
    echo "dist/$NOME.tar.gz"
done
rm -rf dist/stage
