GOLANGCI_LINT_VERSION := v2.15.0
GOLANGCI_LINT ?= $(if $(wildcard bin/golangci-lint),./bin/golangci-lint,golangci-lint)

.PHONY: build test lint tools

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
