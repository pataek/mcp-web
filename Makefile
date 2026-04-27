SHELL := /usr/bin/env bash
COMPOSE ?= docker compose

# Read MCP_PORT from .env if it exists, default to 3000.
MCP_PORT ?= $(shell grep -E '^MCP_PORT=' .env 2>/dev/null | cut -d= -f2)
MCP_PORT := $(if $(MCP_PORT),$(MCP_PORT),3000)

.PHONY: help init build up down restart logs logs-searxng ps shell health smoke clean

help:
	@echo "mcp-web — make targets"
	@echo ""
	@echo "  init           First run: copy .env, generate SearXNG secret_key"
	@echo "  build          Build the mcp-web image"
	@echo "  up             Start mcp-web + searxng in the background"
	@echo "  down           Stop and remove containers"
	@echo "  restart        Restart mcp-web"
	@echo "  logs           Follow mcp-web logs (Ctrl-C to exit)"
	@echo "  logs-searxng   Follow searxng logs"
	@echo "  ps             Show service status"
	@echo "  shell          Open a shell inside the mcp-web container"
	@echo "  health         curl http://127.0.0.1:$(MCP_PORT)/health"
	@echo "  smoke          Send an MCP initialize request and print the response"
	@echo "  clean          down + remove built image and volumes"

init:
	@if [ ! -f .env ]; then \
		cp .env.example .env; \
		echo ".env created from .env.example"; \
	else \
		echo ".env already exists — leaving it alone"; \
	fi
	@if [ ! -f searxng/settings.yml ]; then \
		cp searxng/settings.yml.example searxng/settings.yml; \
		echo "searxng/settings.yml created from settings.yml.example"; \
	fi
	@if grep -q "CHANGE_ME_RUN_make_init" searxng/settings.yml; then \
		SECRET=$$(openssl rand -hex 32 2>/dev/null || head -c 32 /dev/urandom | xxd -p -c 64); \
		if [ -z "$$SECRET" ]; then echo "ERROR: cannot generate secret (need openssl or xxd)"; exit 1; fi; \
		sed -i.bak "s/CHANGE_ME_RUN_make_init/$$SECRET/" searxng/settings.yml; \
		rm -f searxng/settings.yml.bak; \
		echo "SearXNG secret_key generated"; \
	else \
		echo "SearXNG secret_key already set"; \
	fi

build:
	$(COMPOSE) build

up: init
	$(COMPOSE) up -d

down:
	$(COMPOSE) down

restart:
	$(COMPOSE) restart mcp-web

logs:
	$(COMPOSE) logs -f --tail=100 mcp-web

logs-searxng:
	$(COMPOSE) logs -f --tail=100 searxng

ps:
	$(COMPOSE) ps

shell:
	$(COMPOSE) exec mcp-web sh

health:
	@curl -fsS http://127.0.0.1:$(MCP_PORT)/health && echo

smoke:
	@curl -sS -X POST http://127.0.0.1:$(MCP_PORT)/mcp \
		-H 'Content-Type: application/json' \
		-H 'Accept: application/json, text/event-stream' \
		-d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}' \
		| head -c 1000; echo

clean:
	$(COMPOSE) down --rmi local -v
