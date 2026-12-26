# Tossbox: compilar, testar, rodar e empacotar.
# Usa o Go de .ferramentas/go quando existir (veja README, "Compilar").

SHELL := /bin/bash
ENV := source scripts/env.sh &&
VERSION := $(shell cat VERSION)
LDFLAGS := -s -w

# Versão única (computador, servidor, app web e Android) no arquivo VERSION;
# "make check-version" confere as cópias no código. O versionCode do Android
# fica em android/app/build.gradle.kts (veja o comentário lá).
.PHONY: android android-core android-test

.PHONY: all build build-server server-package package-arm64 release-assets build-arm64 test test-go test-race test-ui test-web interop run package deb clean check-version

all: build

build:
	$(ENV) go build -ldflags '$(LDFLAGS)' -o dist/tossboxd ./cmd/tossboxd

# O servidor (opcional, auto-hospedado): binário estático, sem cgo.
build-server:
	$(ENV) go build -ldflags '$(LDFLAGS)' -o dist/tossbox-server ./cmd/tossbox-server

server-package: build-server
	bash deploy/package.sh $(VERSION)

build-arm64:
	$(ENV) GOARCH=arm64 go build -ldflags '$(LDFLAGS)' -o dist/arm64/tossboxd ./cmd/tossboxd
	$(ENV) GOARCH=arm64 go build -ldflags '$(LDFLAGS)' -o dist/arm64/tossbox-server ./cmd/tossbox-server

test: test-go test-ui

test-go: check-version
	$(ENV) go vet ./... && go test -count=1 ./...

# Precisa de gcc (o detector de corridas usa cgo só nos testes).
test-race:
	$(ENV) CGO_ENABLED=1 go test -race -count=1 ./...

test-ui:
	cd ui && QT_QPA_PLATFORM=offscreen python3 -m unittest discover -s tests -v

# App web num Chrome sem tela (precisa de google-chrome e python3-websocket).
test-web: build build-server
	python3 scripts/web-e2e/run.py

interop:
	bash scripts/interop.sh

run: build
	bash scripts/run.sh

package: build
	bash scripts/package.sh $(VERSION)

# Pacote para ARM 64 bits (Raspberry Pi 4/5 e afins): o núcleo é Go puro.
package-arm64:
	ARCH=arm64 bash scripts/package.sh $(VERSION)

# Tudo o que vai numa versão publicada: amd64 e arm64.
release-assets: package package-arm64 server-package

deb: build
	bash scripts/package-deb.sh $(VERSION)

# App Android: núcleo Go com gomobile (AAR) e APK em dist/tossbox-<versão>-android.apk.
android:
	bash scripts/android.sh

android-core:
	bash scripts/android.sh core

android-test:
	bash scripts/android.sh test

check-version:
	bash scripts/check-version.sh

clean:
	rm -rf dist
