BINARY_NAME=logcat
TARGET_DIR=target

.PHONY: build test snapshot clean

build: ## Build target/logcat
	mkdir -p $(TARGET_DIR)
	go build -ldflags "-X main.version=$$(git describe --tags --always --dirty)" -o $(TARGET_DIR)/$(BINARY_NAME) .

test: ## gofmt check, go vet and tests
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...

snapshot: ## Local GoReleaser build into dist/, no publishing
	go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean

clean:
	rm -rf $(TARGET_DIR) dist
