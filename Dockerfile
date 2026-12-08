# syntax=docker/dockerfile:1

# -----------------------------------------------------------------------------
# Stage 1: Build React 19 + HeroUI v3 SPA & compact offline brand icon catalog
# Runs natively on $BUILDPLATFORM to avoid slow QEMU Node/V8 emulation
# -----------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:24-alpine AS web-builder

WORKDIR /src

RUN corepack enable && corepack prepare pnpm@10.32.1 --activate

COPY web/package.json web/pnpm-lock.yaml ./web/
RUN pnpm --dir web install --frozen-lockfile

COPY scripts ./scripts
COPY internal/icons ./internal/icons
COPY web ./web

RUN pnpm --dir web run gen:icons && pnpm --dir web run build

# -----------------------------------------------------------------------------
# Stage 2: Cross-compile zero-CGO static Go binary natively on $BUILDPLATFORM
# -----------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go-builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=0.2.1

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/internal/icons/catalog.json.gz ./internal/icons/catalog.json.gz
COPY --from=web-builder /src/web/dist ./web/dist

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} GOFLAGS=-p=4 \
    go build -trimpath \
    -ldflags="-s -w -X github.com/renewa/renewa/internal/config.DefaultVersion=${VERSION}" \
    -o /out/renewa ./cmd/renewa

# -----------------------------------------------------------------------------
# Stage 3: Minimal single-container Alpine runtime (no Node, no CGO libs)
# -----------------------------------------------------------------------------
FROM alpine:3.21 AS runner

LABEL org.opencontainers.image.title="Renewa" \
      org.opencontainers.image.description="Open-source single-binary subscription, VPS remaining-value & domain/SSL asset manager with built-in BYOK AI Agent" \
      org.opencontainers.image.source="https://github.com/yreidev/renewa" \
      org.opencontainers.image.licenses="MIT"

RUN apk add --no-cache ca-certificates tzdata \
  && addgroup -g 1000 -S renewa \
  && adduser -u 1000 -S -G renewa -h /app renewa \
  && mkdir -p /app/data/uploads/icons \
  && chown -R renewa:renewa /app

WORKDIR /app

COPY --from=go-builder /out/renewa /usr/local/bin/renewa

ENV HOST=0.0.0.0 \
    PORT=3000 \
    DATA_DIR=/app/data \
    TZ=Asia/Taipei \
    LOG_LEVEL=info

EXPOSE 3000

VOLUME ["/app/data"]

USER renewa

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${PORT:-3000}/api/health" || exit 1

CMD ["renewa"]
