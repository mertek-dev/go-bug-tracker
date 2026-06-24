// Command server is the go-bug-tracker entrypoint.
//
// This is the minimal Phase 0 bootstrap: it starts the Fiber HTTP server with
// baseline middleware and a health check. Config parsing, the SQLite store,
// migrations, the worker pool, auth, and the real routes are wired in as Phase 0
// progresses (see docs/roadmap.md, docs/tasks.md).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	logHandler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(logHandler))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	app := fiber.New(fiber.Config{
		AppName:               "go-bug-tracker",
		DisableStartupMessage: true,
	})
	app.Use(recover.New())
	app.Use(logger.New())

	// Health check.
	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	// Placeholder until the real routes land (Phase 0+). Confirms the server is up.
	app.Get("/", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"service": "go-bug-tracker",
			"status":  "scaffolding — see docs/roadmap.md",
		})
	})

	// Start the listener in a goroutine so we can wait for shutdown signals.
	listenErr := make(chan error, 1)
	go func() {
		slog.Info("http server listening", "addr", ":"+port)
		listenErr <- app.Listen(":" + port)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-listenErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		slog.Info("shutdown signal received, draining")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return app.ShutdownWithContext(shutdownCtx)
	}
}
