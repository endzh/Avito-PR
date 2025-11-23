.PHONY: build run test clean docker-build docker-up docker-down migrate-up migrate-down

# Build the application
build:
	go build -o bin/main ./cmd/main.go

# Run the application locally
run:
	go run ./cmd/main.go

# Run the application with seed data
run-seed:
	SEED_DATA=true go run ./cmd/main.go

# Run tests
test:
	go test -v ./...

# Clean build artifacts
clean:
	rm -rf bin/

# Build Docker image
docker-build:
	docker-compose build

# Start services with Docker Compose
docker-up:
	docker-compose up -d

# Start services with Docker Compose and seed data
docker-up-seed:
	SEED_DATA=true docker-compose up -d

# Stop services
docker-down:
	docker-compose down

# Run migrations up
migrate-up:
	migrate -path migrations -database "postgres://postgres:postgres@localhost:5432/avito?sslmode=disable" up

# Run migrations down
migrate-down:
	migrate -path migrations -database "postgres://postgres:postgres@localhost:5432/avito?sslmode=disable" down

# Install dependencies
deps:
	go mod download
	go mod tidy

# Format code
fmt:
	go fmt ./...

# Lint code
lint:
	golangci-lint run

# Run all checks
check: fmt lint test

