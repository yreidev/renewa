.PHONY: all icons web-install web-typecheck web-build build run dev-api dev-web test docker clean

BINARY ?= bin/renewa
GOFLAGS ?= -p=4

all: build

web-install:
	pnpm --dir web install

icons:
	pnpm --dir web run gen:icons

web-typecheck:
	pnpm --dir web run typecheck

web-build:
	pnpm --dir web run build

build: icons web-build
	CGO_ENABLED=0 GOFLAGS=$(GOFLAGS) go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/renewa

run: build
	./$(BINARY)

dev-api:
	GOFLAGS=$(GOFLAGS) go run ./cmd/renewa

dev-web:
	pnpm --dir web run dev

test:
	GOFLAGS=$(GOFLAGS) go test ./internal/...

docker:
	docker build -t renewa:latest .

clean:
	rm -rf bin web/dist/* && touch web/dist/.gitkeep
