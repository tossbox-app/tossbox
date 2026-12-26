# Ambiente de compilação do Tossbox: usa o Go em .ferramentas/ quando existir.
# Uso: . scripts/env.sh
RAIZ="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ -x "$RAIZ/.ferramentas/go/bin/go" ]; then
    export GOROOT="$RAIZ/.ferramentas/go"
    export PATH="$GOROOT/bin:$PATH"
    export GOPATH="$RAIZ/.ferramentas/gopath"
    export GOCACHE="$RAIZ/.ferramentas/cache"
    export GOMODCACHE="$RAIZ/.ferramentas/gopath/pkg/mod"
fi
export GOTOOLCHAIN=local
export CGO_ENABLED=0
export GOFLAGS="${GOFLAGS:--trimpath}"
