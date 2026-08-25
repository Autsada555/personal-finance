.PHONY: setup dev up down build test lint migrate migrate-down seed backup restore logs

setup:
	cd apps/api && go mod download
	cd apps/web && pnpm install --frozen-lockfile
	cd apps/ai-service && uv sync --frozen

dev:
	docker compose up --build

up:
	docker compose up -d --build

down:
	docker compose down

build:
	cd apps/api && go build ./...
	cd apps/web && pnpm build
	cd apps/ai-service && uv run python -m compileall app

test:
	cd apps/api && go test ./...
	cd apps/web && pnpm test -- --run
	cd apps/ai-service && uv run pytest

lint:
	cd apps/api && gofmt -l . && go vet ./...
	cd apps/web && pnpm lint
	cd apps/ai-service && uv run ruff check .

migrate:
	cd apps/api && go run ./cmd/migrate up

migrate-down:
	cd apps/api && go run ./cmd/migrate down

seed:
	cd apps/api && go run ./cmd/seed

backup:
	powershell -NoProfile -File infrastructure/scripts/backup.ps1

restore:
	powershell -NoProfile -File infrastructure/scripts/restore.ps1 -Backup "$(BACKUP)" -ConfirmRestore

logs:
	docker compose logs -f --tail=200
