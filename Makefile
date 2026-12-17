GO ?= go
WASM := web/assets/cncsim.wasm

.PHONY: all wasm build test serve

all: test build

wasm:
	GOOS=js GOARCH=wasm $(GO) build -ldflags="-s -w" -o $(WASM) ./cmd/wasm

build: wasm
	$(GO) build -o cncsim ./cmd/cncsim

test:
	$(GO) test ./...

serve: build
	./cncsim serve --addr 127.0.0.1:8080
