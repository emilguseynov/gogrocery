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

	"gogrocery/internal/handler"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	os.Exit(run())
}

func run() int {
	pool, err := openPool(os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("database", "err", err)
		return 1
	}
	defer pool.Close()

	repo := repository.NewSampleCatalog()
	catalog := service.NewCatalog(repo)
	cartRepo := repository.NewCartMemory()
	orderRepo := repository.NewOrderMemory()
	cartService := service.NewCart(cartRepo, orderRepo, &catalog)
	cartHandler := handler.NewCart(&cartService)
	paymentService := service.NewPayment(repository.NewPaymentMemory(), orderRepo)
	paymentHandler := handler.NewPayment(&paymentService)
	deliveryService := service.NewDelivery(orderRepo)
	deliveryHandler := handler.NewDelivery(&deliveryService)
	catalogHandler := handler.NewCatalog(&catalog)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	catalogHandler.Register(mux)
	cartHandler.Register(mux)
	paymentHandler.Register(mux)
	deliveryHandler.Register(mux)

	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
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

func openPool(databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	if _, err := pgxpool.ParseConfig(databaseURL); err != nil {
		return nil, errors.New("DATABASE_URL is invalid")
	}

	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		return nil, errors.New("database pool could not be created")
	}

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, errors.New("database unreachable")
	}
	return pool, nil
}
