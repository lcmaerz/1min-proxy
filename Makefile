APP_NAME=1min-proxy
MAIN_PATH=./cmd/proxy
DIST_DIR=dist
VERSION ?= dev
LDFLAGS=-X main.version=$(VERSION)

.PHONY: build test vet lint clean run build-all

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(APP_NAME) $(MAIN_PATH)

run:
	go run -ldflags "$(LDFLAGS)" $(MAIN_PATH)

test:
	go test ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

clean:
	rm -rf bin $(DIST_DIR)

build-all:
	mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(APP_NAME)-linux-amd64 $(MAIN_PATH)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(APP_NAME)-linux-arm64 $(MAIN_PATH)
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(APP_NAME)-darwin-arm64 $(MAIN_PATH)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(APP_NAME)-windows-amd64.exe $(MAIN_PATH)
