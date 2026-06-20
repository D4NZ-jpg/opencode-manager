.PHONY: build check fmt lint test run tidy

build:
	go build ./...

check:
	go run . --check

fmt:
	gofmt -w .

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		go vet ./...; \
	fi

test:
	go test ./...

run:
	go run .

tidy:
	go mod tidy
