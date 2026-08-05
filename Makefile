BIN := bin/api
TEST_DB ?= postgres://ecommerce:ecommerce@localhost:5432/ecommerce_test?sslmode=disable

.PHONY: build run test test-integration test-db cover lint fmt up down logs psql clean

build:
	go build -o $(BIN) ./cmd/api

run:
	go run ./cmd/api

# Los tests que necesitan PostgreSQL se saltan solos si no hay TEST_DATABASE_URL.
test:
	go test -race ./...

test-integration: test-db
	TEST_DATABASE_URL="$(TEST_DB)" go test -race ./...

# Crea la base de pruebas si no existe. Va aparte de la de desarrollo porque
# los tests de integración la vacían entera en cada arranque.
test-db:
	docker compose exec -T db psql -U ecommerce -d postgres -tAc \
		"SELECT 1 FROM pg_database WHERE datname='ecommerce_test'" | grep -q 1 || \
		docker compose exec -T db createdb -U ecommerce ecommerce_test

cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

lint:
	gofmt -l .
	go vet ./...

fmt:
	gofmt -w .

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f api

# Abre una sesión psql contra la base de desarrollo del compose.
psql:
	docker compose exec db psql -U ecommerce -d ecommerce

clean:
	rm -rf bin coverage.out
