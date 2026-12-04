.DEFAULT_GOAL := help

WEB_DIST := internal/web/dist
SQLC_VERSION := 1.31.1
DEV_DB_PATH := data/dev.db
# Not 8080, so make dev can run next to the Docker app (web/vite.config.ts proxies here).
DEV_PORT := 8081

.PHONY: help web-install web-build web-stub generate dev dev-db dev-api dev-web test build run docker docker-down clean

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

dev: web-stub dev-db ## Copy the Docker database, then run Go API (:8081) and Vite dev server (:5173)
	$(MAKE) -j2 dev-api dev-web

# shortcut: each run leaves a small snapshot in the container's /tmp (distroless has no rm);
# they go away when the container is recreated (make docker).
dev-db: ## Replace data/dev.db with a copy of the Docker app's database (if it is running)
	@mkdir -p $(dir $(DEV_DB_PATH))
	@if [ -n "$$(docker compose ps -q --status running app 2>/dev/null)" ]; then \
		snap=/tmp/dev-snapshot-$$(date +%s).db; \
		docker compose exec -T app /app backup $$snap >/dev/null && \
		docker compose cp app:$$snap $(DEV_DB_PATH).tmp >/dev/null 2>&1 && \
		rm -f $(DEV_DB_PATH)-wal $(DEV_DB_PATH)-shm && \
		mv $(DEV_DB_PATH).tmp $(DEV_DB_PATH) && \
		echo "dev-db: copied the Docker app's database into $(DEV_DB_PATH)"; \
	else \
		echo "dev-db: the Docker app is not running; keeping $(DEV_DB_PATH)"; \
	fi

dev-api:
	@mkdir -p $(dir $(DEV_DB_PATH))
	PORT=$(DEV_PORT) DB_PATH=$(DEV_DB_PATH) LOG_LEVEL=debug go run ./cmd/server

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
