.PHONY: infra-up infra-down backend web test

infra-up:
	docker compose up -d

infra-down:
	docker compose down

backend:
	cd backend && DATABASE_URL=$${DATABASE_URL:-postgres://cse:cse_local_dev@localhost:5432/cse_monitor?sslmode=disable} go run ./cmd/server

web:
	cd web && pnpm dev

test:
	cd backend && go test -v ./... && go vet ./...
	cd web && pnpm typecheck && pnpm build
