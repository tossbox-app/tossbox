#!/usr/bin/env bash
# Teste de interoperabilidade com o LocalSend oficial (CLI).
# Baixa a versão publicada em github.com/localsend/localsend/releases para uma
# pasta temporária (nunca no sistema), confere o SHA-256 e roda o teste.
# Interop test against the official LocalSend CLI (downloaded to a scratch
# folder, checksum verified).
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/env.sh

VERSAO="${LOCALSEND_VERSION:-1.19.1}"
ARQ="LocalSend-CLI-${VERSAO}-linux-x86-64-musl.tar.gz"
# SHA-256 publicado pelo GitHub para o arquivo da versão 1.19.1.
SHA_1_19_1="62a1d957737e3fbaad5dfdff9d8c527f09e05c1164a185cdaa61b8c2602ededa"
SHA="${LOCALSEND_SHA256:-$SHA_1_19_1}"

PASTA="${TOSSBOX_INTEROP_DIR:-${TMPDIR:-/tmp}/tossbox-interop}"
mkdir -p "$PASTA"
if [ ! -x "$PASTA/localsend-cli" ]; then
    echo "Baixando $ARQ..."
    curl -fsSL -o "$PASTA/$ARQ" "https://github.com/localsend/localsend/releases/download/v${VERSAO}/${ARQ}"
    echo "$SHA  $PASTA/$ARQ" | sha256sum -c -
    tar -xzf "$PASTA/$ARQ" -C "$PASTA" localsend-cli
fi
"$PASTA/localsend-cli" --version
TOSSBOX_LOCALSEND_CLI="$PASTA/localsend-cli" go test -count=1 -v ./internal/interop/
