GOLANGCI_LINT_VERSION := v2.15.0
GOLANGCI_LINT ?= $(if $(wildcard bin/golangci-lint),./bin/golangci-lint,golangci-lint)
IMAGE ?= korzina:latest
COMPOSE_PROFILES_FLAG := $(if $(TELEGRAM_BOT_TOKEN),--profile bot)

.PHONY: build test lint tools docker-build up

build:
	go build ./...

test:
	go test ./...

lint:
	go vet ./...
	$(GOLANGCI_LINT) run ./...

tools:
	GOBIN=$(PWD)/bin GOPROXY=https://proxy.golang.org,direct \
		go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

docker-build:
	docker build -t $(IMAGE) .

up:
	docker compose $(COMPOSE_PROFILES_FLAG) up -d --build
