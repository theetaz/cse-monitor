.PHONY: backend web test build

backend:
	cd backend && go run ./cmd/server

web:
	cd web && pnpm dev

test:
	cd backend && go test -v ./... && go vet ./...
	cd web && pnpm typecheck && pnpm build
