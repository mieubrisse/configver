.DEFAULT_GOAL := all

.PHONY: build test vet lint all

build:
	go build ./...

test:
	go test ./...

vet:
	go vet ./...

lint: vet
	@if command -v golangci-lint > /dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not found, skipping (go vet already ran)"; \
	fi

all: build vet test
