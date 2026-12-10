.PHONY: up down test smoke logs
up:
	docker compose up -d --build
down:
	docker compose down
test:
	go mod tidy
	go vet ./...
	go test -race ./...
smoke:
	bash scripts/smoke-test.sh
logs:
	docker compose logs -f app-1 app-2
