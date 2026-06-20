.PHONY: build check demo-db fmt lint readme-gif test run tidy

DEMO_DB ?= demo/opencode-demo.db

build:
	go build ./...

check:
	go run . --check

demo-db:
	rm -f $(DEMO_DB)
	sqlite3 $(DEMO_DB) < demo/opencode-demo.sql
	go run . --check --db $(DEMO_DB)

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

readme-gif:
	vhs vhs/opencode-manager.tape

tidy:
	go mod tidy
