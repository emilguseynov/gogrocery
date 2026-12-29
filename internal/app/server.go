// Package app assembles the grocery API and manages its lifecycle.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gogrocery/internal/repository/postgres"
)

// Run starts the API, handles shutdown signals, and returns the process exit code.
func Run() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	var router *http.ServeMux
	if os.Getenv("GROCERY_STORAGE") == "memory" {
		router = NewRouter()
	} else {
		pool, err := postgres.OpenPool(os.Getenv("DATABASE_URL"))
		if err != nil {
			slog.Error("database", "err", err)
			return 1
		}
		defer pool.Close()

		router = NewPostgresRouter(pool)
	}
	server := &http.Server{
		Addr:    addr,
		Handler: router,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server stopped", "err", err)
			return 1
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown failed", "err", err)
			return 1
		}
	}
	return 0
}
