BINARY_NAME=logmerge
TARGET_DIR=target

.PHONY: build test snapshot clean

build: ## Build target/logmerge
	mkdir -p $(TARGET_DIR)
	go build -ldflags "-X github.com/duanemay/logmerge/cmd.version=$$(git describe --tags --always --dirty)" -o $(TARGET_DIR)/$(BINARY_NAME) .

test: ## gofmt check, go vet and the Ginkgo suites
	test -z "$$(gofmt -l .)"
	go vet ./...
	go run github.com/onsi/ginkgo/v2/ginkgo -r --race

snapshot: ## Local GoReleaser build into dist/, no publishing
	go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean

clean:
	rm -rf $(TARGET_DIR) dist
