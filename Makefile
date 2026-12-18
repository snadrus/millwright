GO ?= go
WASM := web/assets/cncsim.wasm
SIMCORE_BIN := bin/simcore

.PHONY: all wasm build test serve simcore clean-simcore

all: test build

simcore:
	bash scripts/fetch_simcore.sh

wasm:
	GOOS=js GOARCH=wasm $(GO) build -ldflags="-s -w" -o $(WASM) ./cmd/wasm

build: wasm
	$(GO) build -o cncsim ./cmd/cncsim

test:
	$(GO) test ./...

serve: build
	./cncsim serve --addr 127.0.0.1:8080

clean-simcore:
	rm -rf third_party/simcore $(SIMCORE_BIN)
