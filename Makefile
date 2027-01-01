BINARY := k1s
BUILD_DIR := bin

.PHONY: all build run demo test vet clean install

all: build

build:
	@mkdir -p $(BUILD_DIR)
	go build -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY) ./cmd/k1s

demo: build
	./$(BUILD_DIR)/$(BINARY) --demo

run: build
	./$(BUILD_DIR)/$(BINARY)

test:
	go test -v -race ./...

vet:
	go vet ./...

install:
	go install ./cmd/k1s

release-local:
	@mkdir -p dist
	@for t in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do \
		os=$${t%/*}; arch=$${t#*/}; ext=""; [ "$$os" = "windows" ] && ext=".exe"; \
		echo "Building $$os/$$arch..."; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags="-s -w" -o "dist/$(BINARY)_$${os}_$${arch}$${ext}" ./cmd/k1s; \
	done
	@sha256sum dist/$(BINARY)_* > dist/checksums.txt

clean:
	rm -rf $(BUILD_DIR) dist
