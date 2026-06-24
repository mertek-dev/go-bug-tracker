# syntax=docker/dockerfile:1.7-labs

# Stage 1: build the SPA (Bun). Frontend changes invalidate only this stage and
# the final `dist` COPY layer — never the Go build cache below.
FROM oven/bun:1-alpine AS ui
WORKDIR /app/ui
COPY ui/package.json ui/bun.lock ./
RUN bun install --frozen-lockfile
COPY ui/ ./
RUN bun run build

# Stage 2: build the Go binaries (cgo-free, so no gcc needed). ui/ is excluded
# from the build context here so frontend edits never bust this layer.
FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY --exclude=ui/ . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/run    ./cmd/run

# Stage 3: minimal runtime. The SPA is served as plain files from /app/dist
# (not embedded). `run` injects runtime env into dist at boot, then execs server.
FROM alpine:3.21
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -g 65532 -S app \
 && adduser  -u 65532 -S -G app app \
 && mkdir -p /app/data \
 && chown -R 65532:65532 /app
COPY --from=build --chown=65532:65532 /out/server ./server
COPY --from=build --chown=65532:65532 /out/run    ./run
COPY --from=ui    --chown=65532:65532 /app/ui/dist ./dist
USER 65532:65532
ENV DATA_DIR=/app/data DIST_DIR=/app/dist
EXPOSE 8080
VOLUME ["/app/data"]
ENTRYPOINT ["./run"]
