.PHONY: generate test up
generate: ## OpenAPI spec -> TypeScript types
	cd backend && go run ./cmd/mxmail openapi > ../frontend/src/lib/api/openapi.json
	cd frontend && npx -y openapi-typescript@7.13.0 src/lib/api/openapi.json -o src/lib/api/schema.d.ts
test:
	cd backend && test -z "$$(gofmt -l .)" && go vet ./... && go test ./...
	cd frontend && npm run check
up:
	docker compose up -d --build
