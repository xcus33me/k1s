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

clean:
	rm -rf $(BUILD_DIR)
