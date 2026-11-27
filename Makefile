.PHONY: build build-web build-hub build-client dev-hub dev-web test clean

build: build-web build-hub build-client

build-web:
	cd frontend && npm run build
	rm -rf backend/webdist/dist/*
	cp -R frontend/dist/* backend/webdist/dist/

build-hub:
	mkdir -p bin
	cd backend && go build -buildvcs=false -o ../bin/teef ./cmd/teef

build-client:
	mkdir -p bin
	cd backend && go build -buildvcs=false -o ../bin/teefd ./cmd/teefd

dev-hub:
	cd backend && go run ./cmd/teef --sim

dev-web:
	cd frontend && npm run dev

test:
	cd backend && go test ./...

clean:
	rm -rf bin frontend/dist
