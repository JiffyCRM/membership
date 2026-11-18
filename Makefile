.PHONY: generate migrate test test-unit test-integration run build docker-build version

VERSION ?= $(shell cat VERSION)
LDFLAGS := -X github.com/JiffyCRM/membership/internal/version.Version=$(VERSION)
DATABASE_URL ?= postgres://membership:membership@localhost:5434/membership?sslmode=disable

generate:
	./scripts/generate.sh

migrate:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate up

test:
	go test ./...

test-unit:
	go test ./internal/...

test-integration:
	go test ./internal/store -v

run:
	go run -ldflags "$(LDFLAGS)" ./cmd/server

build:
	go build -ldflags "$(LDFLAGS)" -o bin/membership ./cmd/server

docker-build:
	docker build --build-arg VERSION="$(VERSION)" -t membership:$(VERSION) .

version:
	@echo "$(VERSION)"
