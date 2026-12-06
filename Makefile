BIN ?= $(HOME)/.local/bin

.PHONY: build test install

build:
	go build -o bin/tlar ./cmd/tlar

test:
	go vet ./... && go test ./...

install:
	GOBIN=$(BIN) go install ./cmd/tlar
	@echo "installed $(BIN)/tlar"
