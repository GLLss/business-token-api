.PHONY: test build dev fmt migrate-up migrate-down

test:
	go test ./...
	cd web && npm test -- --run

build:
	go build ./cmd/api
	go build ./cmd/worker
	cd web && npm run build

dev:
	docker compose up -d
	go build -o .dev/api ./cmd/api
	go build -o .dev/worker ./cmd/worker
	trap 'kill $$api_pid $$worker_pid $$web_pid 2>/dev/null || true' INT TERM EXIT; \
	.dev/api & api_pid=$$!; \
	.dev/worker & worker_pid=$$!; \
	(cd web && npm run dev -- --host 127.0.0.1) & web_pid=$$!; \
	wait

fmt:
	go fmt ./...

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down
