.PHONY: dev build test test-integration tidy fmt release-linux

export GOCACHE := $(CURDIR)/.gocache
export GOMODCACHE := $(CURDIR)/.gomodcache
export GOPATH := $(CURDIR)/.gopath
export PATH := /opt/homebrew/bin:$(PATH)

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X myopenbase/internal/version.Version=$(VERSION)

dev:
	cd web && npm run dev & echo $$! > .vite.pid
	go run ./cmd/myopenbase serve --dev --vite http://127.0.0.1:5173; \
	kill `cat .vite.pid` || true

build:
	cd web && npm ci && npm run build
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/myopenbase ./cmd/myopenbase

test:
	go test ./...

test-integration:
	go test -tags integration -count=1 -timeout 20m ./internal/integration

tidy:
	go mod tidy

fmt:
	gofmt -w ./cmd ./internal

release-linux:
	cd web && npm ci && npm run build
	mkdir -p build/myopenbase
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o build/myopenbase/myopenbase ./cmd/myopenbase
	cp scripts/install.sh deploy/myopenbase.service build/myopenbase/
	tar -C build -czf build/myopenbase-linux-amd64.tar.gz myopenbase
	@echo "Wrote build/myopenbase-linux-amd64.tar.gz"
