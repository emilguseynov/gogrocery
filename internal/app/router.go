package app

import (
	"net/http"

	"gogrocery/internal/handler/http"
	"gogrocery/internal/repository/memory"
	"gogrocery/internal/repository/postgres"
	"gogrocery/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewRouter builds the API with fresh in-memory repositories.
func NewRouter() *http.ServeMux {
	orders := memory.NewOrder()
	catalog := service.NewCatalog(memory.NewSampleCatalog())
	cart := service.NewCart(memory.NewCart(), orders, &catalog)
	payment := service.NewPayment(memory.NewPayment(), orders)
	delivery := service.NewDelivery(orders)

	return routes(&catalog, &cart, &payment, &delivery)
}

func NewPostgresRouter(pool *pgxpool.Pool) *http.ServeMux {
	orders := postgres.NewOrder(pool)
	catalog := service.NewCatalog(postgres.NewCatalog(pool))
	cart := service.NewTransactionalCart(postgres.NewCart(pool), orders, &catalog)
	payment := service.NewTransactionalPayment(postgres.NewPayment(pool), orders)
	delivery := service.NewDelivery(orders)
	return routes(&catalog, &cart, &payment, &delivery)
}

func routes(catalog *service.Catalog, cart *service.Cart, payment *service.Payment, delivery *service.Delivery) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httphandler.Health)
	httphandler.NewCatalog(catalog).Register(mux)
	httphandler.NewCart(cart).Register(mux)
	httphandler.NewPayment(payment).Register(mux)
	httphandler.NewDelivery(delivery).Register(mux)
	return mux
}
