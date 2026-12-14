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
)

func main() {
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
	handler := handler.NewCatalog(&catalog)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	handler.Register(mux)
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
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown failed", "err", err)
			os.Exit(1)
		}
	}
}
