#!/usr/bin/env bash
# Compila o app Android: núcleo Go (gomobile bind → AAR) e APK (Gradle).
# Uso: scripts/android.sh [core|apk|test]   (sem argumento: core + apk)
# Ferramentas em .ferramentas/ (JDK, SDK, NDK, gomobile); veja android/README.md.
set -euo pipefail
RAIZ="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$RAIZ"
source scripts/env.sh
F="$RAIZ/.ferramentas"
export JAVA_HOME="${JAVA_HOME:-$F/jdk}"
export ANDROID_HOME="${ANDROID_HOME:-$F/android-sdk}"
export ANDROID_USER_HOME="${ANDROID_USER_HOME:-$F/android-user}"
export GRADLE_USER_HOME="${GRADLE_USER_HOME:-$F/gradle}"
# Versões fixas (Go, NDK): android/versoes.env. gomobile: a de android/golib/go.mod.
source android/versoes.env
NDK="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/$NDK_VERSION}"
[ -d "$NDK" ] || { echo "falta o NDK $NDK_VERSION em $NDK (sdkmanager 'ndk;$NDK_VERSION')" >&2; exit 1; }
export ANDROID_NDK_HOME="$NDK"
export PATH="$JAVA_HOME/bin:${GOPATH:-$HOME/go}/bin:$PATH"
if [ "$(go env GOVERSION)" != "$GO_VERSION" ]; then
    echo "aviso: Go $(go env GOVERSION), mas a versão fixada é $GO_VERSION (o APK pode não sair idêntico)" >&2
fi

VERSAO=$(cat VERSION)
# Alvos: celulares (arm64, arm 32 bits) e emuladores/Chromebooks (x86_64).
ALVOS="${ANDROID_TARGETS:-android/arm64,android/arm,android/amd64}"

core() {
    # gomobile e gobind compilados do código, na versão de android/golib/go.mod.
    (cd android/golib && go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind)
    mkdir -p android/app/libs
    # O gomobile grava no binário o caminho absoluto do módulo local (replace em
    # android/golib/go.mod). Para o APK sair idêntico em qualquer máquina (e sem
    # o caminho de quem compilou), o código Go é copiado para um caminho fixo.
    local fixo="${TOSSBOX_GOMOBILE_DIR:-/tmp/tossbox-gomobile}"
    rm -rf "$fixo"; mkdir -p "$fixo/android"
    cp -r go.mod go.sum internal "$fixo/"
    cp -r android/golib "$fixo/android/"
    # -checklinkname=0: o pacote anet (interfaces de rede no Android 11+) usa go:linkname.
    (cd "$fixo/android/golib" && CGO_ENABLED=1 GOFLAGS="-trimpath -buildvcs=false" gomobile bind -target="$ALVOS" -androidapi 26 \
        -javapkg io.github.tossbox_app -trimpath -ldflags "-s -w -checklinkname=0 -buildid=" \
        -o "$RAIZ/android/app/libs/tbcore.aar" .)
    rm -rf "$fixo"
    rm -f android/app/libs/tbcore-sources.jar
}

apk() {
    [ -f android/app/libs/tbcore.aar ] || core
    (cd android && ./gradlew --no-daemon -q :app:assembleRelease)
    mkdir -p dist
    local saida=android/app/build/outputs/apk/release
    if [ -f "$saida/app-release.apk" ]; then
        cp "$saida/app-release.apk" "dist/tossbox-$VERSAO-android.apk"
        echo "dist/tossbox-$VERSAO-android.apk"
    else
        # Sem a chave (keystore.properties): APK sem assinatura, como o F-Droid compila.
        cp "$saida/app-release-unsigned.apk" "dist/tossbox-$VERSAO-android-unsigned.apk"
        echo "dist/tossbox-$VERSAO-android-unsigned.apk (sem assinatura)"
    fi
}

test_() {
    (cd android/golib && go vet . && go test -count=1 .)
    [ -f android/app/libs/tbcore.aar ] || core
    (cd android && ./gradlew --no-daemon -q :app:testDebugUnitTest)
    echo "testes do app Android: ok"
}

case "${1:-all}" in
    core) core ;;
    apk) apk ;;
    test) test_ ;;
    all) core; apk ;;
    *) echo "uso: $0 [core|apk|test]" >&2; exit 2 ;;
esac
