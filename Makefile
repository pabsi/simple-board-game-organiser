.DEFAULT_GOAL := help

WEB_DIST := internal/web/dist
SQLC_VERSION := 1.31.1
DEV_DB_PATH := data/dev.db

.PHONY: help web-install web-build web-stub generate dev dev-api dev-web test build run docker docker-down clean

help: ## Show available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-12s %s\n", $$1, $$2}'

web-install: ## Install frontend dependencies (npm ci)
	cd web && npm ci

web-build: ## Build the frontend into internal/web/dist
	cd web && npm run build

web-stub: ## Create a placeholder dist so Go compiles without a frontend build
	@test -f $(WEB_DIST)/index.html || { mkdir -p $(WEB_DIST) && echo "<!doctype html><title>stub</title><p>Frontend not built. Run make web-build.</p>" > $(WEB_DIST)/index.html; }

generate: ## Generate Go code from SQL with sqlc (runs in Docker)
	docker run --rm -u "$$(id -u):$$(id -g)" -v "$(CURDIR):/src" -w /src sqlc/sqlc:$(SQLC_VERSION) generate

dev: web-stub ## Run Go API (:8080) and Vite dev server (:5173) together
	$(MAKE) -j2 dev-api dev-web

dev-api:
	@mkdir -p $(dir $(DEV_DB_PATH))
	DB_PATH=$(DEV_DB_PATH) LOG_LEVEL=debug go run ./cmd/server

dev-web:
	cd web && npm run dev

test: web-stub ## Run Go tests
	go vet ./...
	go test ./...

build: web-build ## Build the single binary into bin/server
	CGO_ENABLED=0 go build -trimpath -o bin/server ./cmd/server

run: build ## Build and run the binary locally
	@mkdir -p $(dir $(DEV_DB_PATH))
	DB_PATH=$(DEV_DB_PATH) ./bin/server

docker: ## Build the image and start it with Docker Compose
	docker compose build
	docker compose up -d

docker-down: ## Stop the Compose stack (keeps the data volume)
	docker compose down

clean: ## Remove build output
	rm -rf bin $(WEB_DIST)
