APP      := latex-host-tui
MODULE  := github.com/latex-gg/latex-host-tui
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist

.PHONY: all build clean tidy run release \
	linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64

all: build

tidy:
	go mod tidy

build:
	go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(APP) .

run: build
	./$(DIST)/$(APP)

linux-amd64:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(APP)-linux-amd64 .

linux-arm64:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(APP)-linux-arm64 .

darwin-amd64:
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(APP)-darwin-amd64 .

darwin-arm64:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(APP)-darwin-arm64 .

windows-amd64:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(APP)-windows-amd64.exe .

release:
	./scripts/build-all.sh

clean:
	rm -rf $(DIST)
