VERSION ?= v0.1.0
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || /Library/Developer/CommandLineTools/usr/bin/git rev-parse --short HEAD 2>/dev/null || echo dev)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/ayyshim/teef/backend/internal/version.Version=$(VERSION) \
	-X github.com/ayyshim/teef/backend/internal/version.Commit=$(COMMIT) \
	-X github.com/ayyshim/teef/backend/internal/version.BuildDate=$(DATE)

.PHONY: build build-prod build-web build-hub build-client release dev-hub dev-web test clean

build: build-prod

build-prod: build-web build-hub build-client

build-web:
	cd frontend && npm run lint && npm run build
	rm -rf backend/webdist/dist/*
	touch backend/webdist/dist/.gitkeep
	cp -R frontend/dist/* backend/webdist/dist/

build-hub:
	mkdir -p bin
	cd backend && CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o ../bin/teef ./cmd/teef

build-client:
	mkdir -p bin
	cd backend && CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o ../bin/teefd ./cmd/teefd

release: build-web
	mkdir -p dist/release
	rm -rf dist/release/*
	@for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do \
		os=$${target%/*}; arch=$${target#*/}; ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		echo "Building teef & teefd for $$os/$$arch ($(VERSION))..."; \
		(cd backend && CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o "../dist/release/teef_$${os}_$${arch}$${ext}" ./cmd/teef); \
		(cd backend && CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -buildvcs=false -trimpath -ldflags "$(LDFLAGS)" -o "../dist/release/teefd_$${os}_$${arch}$${ext}" ./cmd/teefd); \
	done
	cd dist/release && shasum -a 256 teef_* teefd_* > checksums.txt

dev-hub:
	cd backend && go run ./cmd/teef start --foreground --sim

dev-web:
	cd frontend && npm run dev

test:
	cd backend && go test -count=1 ./...
	cd frontend && npm run lint

clean:
	rm -rf bin dist frontend/dist
