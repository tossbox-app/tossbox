#!/usr/bin/env bash
# Confere se todas as cópias da versão no código são iguais ao arquivo VERSION.
# Checks that every copy of the version in the code matches the VERSION file.
set -euo pipefail
cd "$(dirname "$0")/.."
V="$(cat VERSION)"
falha=0
confere() { # arquivo, valor encontrado
    if [ "$2" != "$V" ]; then echo "versão diferente em $1: '$2' (VERSION: '$V')" >&2; falha=1; fi
}
confere internal/core/types.go "$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/core/types.go)"
confere internal/server/server.go "$(sed -n 's/^var Version = "\(.*\)"/\1/p' internal/server/server.go)"
confere android/golib/tbcore.go "$(sed -n 's/^const Version = "\(.*\)"/\1/p' android/golib/tbcore.go)"
confere ui/tossbox/__init__.py "$(sed -n 's/^VERSION = "\(.*\)"/\1/p' ui/tossbox/__init__.py)"
confere internal/server/web/app.js "$(sed -n 's/^const VERSION = "\(.*\)";/\1/p' internal/server/web/app.js)"
confere internal/server/web/sw.js "$(sed -n 's/^const CACHE = "tossbox-\(.*\)-[0-9]*";/\1/p' internal/server/web/sw.js)"
[ "$falha" = 0 ] && echo "versão $V: ok"
exit "$falha"
