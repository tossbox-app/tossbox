# Tossbox: compilar, testar, rodar e empacotar.
# Usa o Go de .ferramentas/go quando existir (veja README, "Compilar").

SHELL := /bin/bash
ENV := source scripts/env.sh &&
VERSION := 0.1.0-alpha
LDFLAGS := -s -w

.PHONY: all build build-arm64 test test-go test-race test-ui interop run package deb clean

all: build

build:
	$(ENV) go build -ldflags '$(LDFLAGS)' -o dist/tossboxd ./cmd/tossboxd

build-arm64:
	$(ENV) GOARCH=arm64 go build -ldflags '$(LDFLAGS)' -o dist/arm64/tossboxd ./cmd/tossboxd

test: test-go test-ui

test-go:
	$(ENV) go vet ./... && go test -count=1 ./...

# Precisa de gcc (o detector de corridas usa cgo só nos testes).
test-race:
	$(ENV) CGO_ENABLED=1 go test -race -count=1 ./...

test-ui:
	cd ui && QT_QPA_PLATFORM=offscreen python3 -m unittest discover -s tests -v

interop:
	bash scripts/interop.sh

run: build
	bash scripts/run.sh

package: build
	bash scripts/package.sh $(VERSION)

deb: build
	bash scripts/package-deb.sh $(VERSION)

clean:
	rm -rf dist
