# syntax=docker/dockerfile:1

# Stage 1: build the React frontend with Bun.
FROM oven/bun:1-alpine AS ui
WORKDIR /app/ui
COPY ui/package.json ui/bun.lock ./
RUN bun install --frozen-lockfile
COPY ui/ ./
RUN bun run build

# Stage 2: build the Go backend (embeds ui/dist via go:embed).
FROM golang:1.26-alpine AS backend
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /app/ui/dist ./ui/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -buildid=" \
    -tags "netgo osusergo" -o server ./cmd/server

# Stage 3: minimal runtime.
FROM alpine:3.21
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 65532 -S app \
    && adduser  -u 65532 -S -G app app \
    && mkdir -p /app/data \
    && chown -R 65532:65532 /app
COPY --from=backend --chown=65532:65532 /app/server ./server
USER 65532:65532
ENV DATA_DIR=/app/data
EXPOSE 8080
VOLUME ["/app/data"]
ENTRYPOINT ["./server"]
