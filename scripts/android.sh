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
NDK="${ANDROID_NDK_HOME:-$(ls -d "$ANDROID_HOME"/ndk/* 2>/dev/null | sort -V | tail -1)}"
export ANDROID_NDK_HOME="$NDK"
export PATH="$JAVA_HOME/bin:${GOPATH:-$HOME/go}/bin:$PATH"

VERSAO=$(sed -n 's/^val tossboxVersion = "\(.*\)"/\1/p' android/app/build.gradle.kts)
# Alvos: celulares (arm64, arm 32 bits) e emuladores/Chromebooks (x86_64).
ALVOS="${ANDROID_TARGETS:-android/arm64,android/arm,android/amd64}"

core() {
    command -v gomobile >/dev/null || { echo "falta o gomobile: go install golang.org/x/mobile/cmd/gomobile@latest golang.org/x/mobile/cmd/gobind@latest" >&2; exit 1; }
    mkdir -p android/app/libs
    # -checklinkname=0: o pacote anet (interfaces de rede no Android 11+) usa go:linkname.
    (cd android/golib && CGO_ENABLED=1 gomobile bind -target="$ALVOS" -androidapi 26 \
        -javapkg io.github.tossbox_app -trimpath -ldflags "-s -w -checklinkname=0 -buildid=" \
        -o ../app/libs/tbcore.aar .)
    rm -f android/app/libs/tbcore-sources.jar
}

apk() {
    [ -f android/app/libs/tbcore.aar ] || core
    (cd android && ./gradlew --no-daemon -q :app:assembleRelease)
    mkdir -p dist
    cp android/app/build/outputs/apk/release/app-release.apk "dist/tossbox-$VERSAO-android.apk"
    echo "dist/tossbox-$VERSAO-android.apk"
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
