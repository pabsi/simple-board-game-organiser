.DEFAULT_GOAL := help

WEB_DIST := internal/web/dist
SQLC_VERSION := 1.31.1
DEV_DB_PATH := data/dev.db
# Not 8080, so make dev can run next to the Docker app (web/vite.config.ts proxies here).
DEV_PORT := 8081
BACKUP_DIR := backups
PROD_SNAPSHOT := $(BACKUP_DIR)/.prod.db
TODAY := $(shell date +%F)
# make restore-db 2026-12-04 (or DATE=2026-12-04): the date is an argument, not a target.
DATE ?= $(word 2,$(MAKECMDGOALS))
ifeq ($(firstword $(MAKECMDGOALS)),restore-db)
ifneq ($(word 2,$(MAKECMDGOALS)),)
$(word 2,$(MAKECMDGOALS)):
	@:
endif
endif

.PHONY: help web-install web-build web-stub generate dev dev-db dev-api dev-web prod-snapshot backup backup-games backup-members backup-sessions restore-db test build run docker docker-down clean

help: ## Show available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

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

# shortcut: each run leaves a small snapshot (and a copy of the pictures) in the container's /tmp
# (distroless has no rm); they go away when the container is recreated (make docker).
dev-db: ## Replace data/dev.db and data/images with a copy of the Docker app's data (if it is running)
	@mkdir -p $(dir $(DEV_DB_PATH))
	@if [ -n "$$(docker compose ps -q --status running app 2>/dev/null)" ]; then \
		snap=/tmp/dev-snapshot-$$(date +%s).db; \
		docker compose exec -T app /app backup $$snap >/dev/null && \
		docker compose cp app:$$snap $(DEV_DB_PATH).tmp >/dev/null 2>&1 && \
		rm -f $(DEV_DB_PATH)-wal $(DEV_DB_PATH)-shm && \
		mv $(DEV_DB_PATH).tmp $(DEV_DB_PATH) && \
		rm -rf $(dir $(DEV_DB_PATH))images && \
		{ docker compose cp app:$$snap-images $(dir $(DEV_DB_PATH))images >/dev/null 2>&1 || true; } && \
		echo "dev-db: copied the Docker app's database and pictures into $(dir $(DEV_DB_PATH))"; \
	else \
		echo "dev-db: the Docker app is not running; keeping $(DEV_DB_PATH)"; \
	fi

# Copies the Docker app's database to $(PROD_SNAPSHOT) with the app's backup command (same shortcut as dev-db).
prod-snapshot:
	@test -n "$$(docker compose ps -q --status running app 2>/dev/null)" || { echo "the Docker app is not running (make docker)" >&2; exit 1; }
	@mkdir -p $(BACKUP_DIR)
	@snap=/tmp/snapshot-$$(date +%s%N).db; \
	docker compose exec -T app /app backup $$snap >/dev/null && \
	docker compose cp app:$$snap $(PROD_SNAPSHOT).tmp >/dev/null 2>&1 && \
	mv $(PROD_SNAPSHOT).tmp $(PROD_SNAPSHOT) && \
	rm -rf $(BACKUP_DIR)/.prod-images && \
	{ docker compose cp app:$$snap-images $(BACKUP_DIR)/.prod-images >/dev/null 2>&1 || true; }

# $(1): file name suffix; $(2): tables, in insert order. Each file replaces its tables' rows.
define dump
	@{ echo 'PRAGMA foreign_keys=OFF;' && echo 'BEGIN;' && \
	  for t in $(2); do echo "DELETE FROM $$t;"; done && \
	  sqlite3 -bail $(PROD_SNAPSHOT) '.dump --data-only $(2)' && \
	  echo 'COMMIT;'; } > $(BACKUP_DIR)/$(TODAY)-$(1).sql.tmp
	@mv $(BACKUP_DIR)/$(TODAY)-$(1).sql.tmp $(BACKUP_DIR)/$(TODAY)-$(1).sql
	@echo "backup: wrote $(BACKUP_DIR)/$(TODAY)-$(1).sql"
endef

backup: backup-games backup-members backup-sessions ## Back up the Docker app's data to backups/<date>-*.sql
	$(call dump,settings,settings)

backup-games: prod-snapshot ## Back up only the games, and their downloaded pictures to backups/<date>-images
	$(call dump,games,games)
	@rm -rf $(BACKUP_DIR)/$(TODAY)-images
	@if [ -d $(BACKUP_DIR)/.prod-images ]; then \
		cp -r $(BACKUP_DIR)/.prod-images $(BACKUP_DIR)/$(TODAY)-images && echo "backup: wrote $(BACKUP_DIR)/$(TODAY)-images"; \
	fi

backup-members: prod-snapshot ## Back up only the members (players)
	$(call dump,members,members)

backup-sessions: prod-snapshot ## Back up only sessions, their players and winners, and ratings
	$(call dump,sessions,sessions session_players ratings)

# Applies the date's files to a fresh snapshot, checks it, then swaps it in while the app is stopped,
# adding the date's pictures, if any, to the app's.
# shortcut: writes made between the snapshot and the stop are lost, and pictures no game uses any more
# stay on disk; fine for a home app.
restore-db: ## Restore backups/<date>-*.sql into the Docker app: make restore-db 2026-12-04
	@test -n "$(DATE)" || { echo "usage: make restore-db YYYY-MM-DD" >&2; exit 1; }
	@ls $(BACKUP_DIR)/$(DATE)-*.sql >/dev/null 2>&1 || { echo "restore-db: no $(BACKUP_DIR)/$(DATE)-*.sql files" >&2; exit 1; }
	@$(MAKE) -s prod-snapshot
	@cp $(PROD_SNAPSHOT) $(BACKUP_DIR)/pre-restore-$$(date +%Y%m%dT%H%M%S).db
	@# Triggers are off while loading: ratings kept after their session was deleted (R7) fail ratings_require_play_insert.
	@sqlite3 -bail $(PROD_SNAPSHOT) "SELECT sql || ';' FROM sqlite_schema WHERE type = 'trigger'" > $(BACKUP_DIR)/.triggers.sql
	@sqlite3 -bail $(PROD_SNAPSHOT) "SELECT 'DROP TRIGGER ' || name || ';' FROM sqlite_schema WHERE type = 'trigger'" | sqlite3 -bail $(PROD_SNAPSHOT)
	@for k in games members sessions settings; do \
		f=$(BACKUP_DIR)/$(DATE)-$$k.sql; [ -f $$f ] || continue; \
		echo "restore-db: applying $$f"; sqlite3 -bail $(PROD_SNAPSHOT) < $$f || exit 1; \
	done
	@sqlite3 -bail $(PROD_SNAPSHOT) < $(BACKUP_DIR)/.triggers.sql
	@test -z "$$(sqlite3 $(PROD_SNAPSHOT) 'PRAGMA foreign_key_check')" || { echo "restore-db: the result has rows pointing at missing games, members or sessions; nothing was changed" >&2; exit 1; }
	docker compose stop app
	@docker run --rm --volumes-from "$$(docker compose ps -aq app)" -v "$(CURDIR)/$(BACKUP_DIR)":/backup:ro alpine:3 \
		sh -c 'rm -f /data/app.db-wal /data/app.db-shm && cp /backup/.prod.db /data/app.db && chown 65532:65532 /data/app.db && \
			if [ -d /backup/$(DATE)-images ]; then mkdir -p /data/images && cp -r /backup/$(DATE)-images/. /data/images/ && chown -R 65532:65532 /data/images; fi'; \
	status=$$?; docker compose start app; exit $$status
	@echo "restore-db: restored $(DATE); the previous data is in $(BACKUP_DIR)/pre-restore-*.db"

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
