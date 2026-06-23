.PHONY: dev build test test-race lint fmt migrate openapi-lint clean

# Run backend (air live-reload) + frontend (vite) together.
dev:
	cat concurrently.yaml | go run github.com/sandrolain/goncurrently@v1.2.0

# Build the React app, then compile a single static Go binary that embeds it.
build:
	bun --cwd=ui install --frozen-lockfile && bun --cwd=ui run build && \
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o app.bin ./cmd/server

test:
	go test ./...

test-race:
	go test -race ./...

lint:
	go vet ./... && gofmt -l .

fmt:
	gofmt -w .

# Apply DB migrations against $DATABASE_URL (uses the server's built-in migrate command).
migrate:
	go run ./cmd/server migrate up

openapi-lint:
	bunx @redocly/cli lint docs/openapi.yaml

clean:
	rm -f app.bin && rm -rf tmp ui/dist
