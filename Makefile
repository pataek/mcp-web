SHELL := /usr/bin/env bash

IMAGE      ?= mcp-web:latest
HOST       ?= your-host
REMOTE_DIR ?= /opt/mcp
MCP_PORT   ?= $(shell grep -E '^MCP_PORT=' .env 2>/dev/null | cut -d= -f2)
MCP_PORT   := $(if $(MCP_PORT),$(MCP_PORT),3502)

.PHONY: help build test lint fmt vet check run image deploy health smoke clean

help:
	@echo "mcp-web (Go) — make targets"
	@echo ""
	@echo "  build     Compile the binary to ./bin/mcp-web"
	@echo "  test      Run unit tests"
	@echo "  lint      Run golangci-lint"
	@echo "  fmt       gofmt -w on all sources"
	@echo "  vet       go vet"
	@echo "  check     fmt + vet + lint + test (run before committing)"
	@echo "  run       Run locally (go run), PORT from .env or 3502"
	@echo "  image     Build the Docker image ($(IMAGE))"
	@echo "  deploy    docker save | ssh $(HOST) docker load + compose up in $(REMOTE_DIR)"
	@echo "  health    curl http://127.0.0.1:$(MCP_PORT)/health"
	@echo "  smoke     Send an MCP initialize request locally"
	@echo "  clean     Remove ./bin"

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/mcp-web ./cmd/mcp-web

test:
	go test ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -w cmd/ internal/

vet:
	go vet ./...

check: fmt vet lint test

run:
	PORT=$(MCP_PORT) go run ./cmd/mcp-web

image:
	docker build -t $(IMAGE) .

# Build locally, ship the image to the host, and bring the stack up.
deploy: image
	docker save $(IMAGE) | ssh $(HOST) 'sudo docker load'
	ssh $(HOST) 'mkdir -p /tmp/mcp-web-deploy'
	scp docker-compose.yaml .env $(HOST):/tmp/mcp-web-deploy/
	ssh $(HOST) 'sudo mkdir -p $(REMOTE_DIR) && sudo cp /tmp/mcp-web-deploy/* $(REMOTE_DIR)/ && cd $(REMOTE_DIR) && sudo docker compose up -d'

health:
	@curl -fsS http://127.0.0.1:$(MCP_PORT)/health && echo

smoke:
	@curl -sS -X POST http://127.0.0.1:$(MCP_PORT)/mcp \
		-H 'Content-Type: application/json' \
		-H 'Accept: application/json, text/event-stream' \
		-d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}' \
		| head -c 1000; echo

clean:
	rm -rf bin
