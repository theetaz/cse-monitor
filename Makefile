.PHONY: infra-up infra-down backend web tui mcp test

infra-up:
	docker compose up -d

infra-down:
	docker compose down

backend:
	cd backend && DATABASE_URL=$${DATABASE_URL:-postgres://cse:cse_local_dev@localhost:5432/cse_monitor?sslmode=disable} REDIS_URL=$${REDIS_URL:-redis://localhost:6379/0} go run ./cmd/server

web:
	cd web && pnpm dev

tui:
	cd tui && go run .

mcp:
	cd backend && go run ./cmd/mcp

test:
	cd backend && go test -v ./... && go vet ./...
	cd tui && go vet ./... && go build -o /tmp/cse-tui-check . && rm -f /tmp/cse-tui-check
	cd web && pnpm typecheck && pnpm build
