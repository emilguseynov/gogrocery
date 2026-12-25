package app

import (
	"net/http"

	"gogrocery/internal/handler/http"
	"gogrocery/internal/repository/memory"
	"gogrocery/internal/service"
)

// NewRouter builds the API with fresh in-memory repositories.
func NewRouter() *http.ServeMux {
	orders := memory.NewOrder()
	catalog := service.NewCatalog(memory.NewSampleCatalog())
	cart := service.NewCart(memory.NewCart(), orders, &catalog)
	payment := service.NewPayment(memory.NewPayment(), orders)
	delivery := service.NewDelivery(orders)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httphandler.Health)
	httphandler.NewCatalog(&catalog).Register(mux)
	httphandler.NewCart(&cart).Register(mux)
	httphandler.NewPayment(&payment).Register(mux)
	httphandler.NewDelivery(&delivery).Register(mux)
	return mux
}
