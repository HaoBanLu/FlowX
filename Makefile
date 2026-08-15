.PHONY: dev down logs test lint generate migrate-up migrate-status seed ci-check ci-test smoke-test load-test

ENV_FILE ?= $(if $(wildcard .env),.env,.env.example)
COMPOSE = docker compose --env-file $(ENV_FILE) -f deploy/compose.dev.yml

dev:
	$(COMPOSE) up --build

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f --tail=200

test:
	$(COMPOSE) run --rm control-api go test ./...
	$(COMPOSE) run --rm admin-web pnpm test

lint:
	$(COMPOSE) run --rm control-api go vet ./...
	$(COMPOSE) run --rm admin-web pnpm typecheck

generate:
	$(COMPOSE) run --rm control-api go generate ./...

migrate-up:
	$(COMPOSE) --profile tools run --rm migrator postgres up
	$(COMPOSE) --profile tools run --rm migrator clickhouse up

migrate-status:
	$(COMPOSE) --profile tools run --rm migrator postgres status
	$(COMPOSE) --profile tools run --rm migrator clickhouse status

seed:
	$(COMPOSE) run --rm control-api go run ./cmd/seed

ci-check:
	docker run --rm -v "$$(pwd)/backend:/src" -w /src golang:1.26-alpine sh -c 'test -z "$$(gofmt -l .)" && go vet ./...'
	docker run --rm -v "$$(pwd)/frontend/admin-web:/src" -w /src node:24-alpine sh -c "corepack enable && pnpm install --frozen-lockfile && pnpm lint && pnpm typecheck"

ci-test:
	docker run --rm -v "$$(pwd)/backend:/src" -w /src golang:1.26-alpine go test ./...
	docker run --rm -v "$$(pwd)/frontend/admin-web:/src" -w /src node:24-alpine sh -c "corepack enable && pnpm install --frozen-lockfile && pnpm test && pnpm build"

smoke-test:
	sh deploy/tests/smoke.sh

load-test:
	test -n "$${FLOWX_TARGET}"
	docker run --rm -i --network host -e FLOWX_TARGET -e FLOWX_RATE -e FLOWX_DURATION grafana/k6:0.57.0 run - < deploy/load/gateway.js
