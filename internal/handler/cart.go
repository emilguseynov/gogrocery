package handler

import (
	"net/http"

	"gogrocery/internal/service"
)

type Cart struct {
	service *service.Cart
}

func NewCart(service *service.Cart) Cart {
	return Cart{service: service}
}

func (h *Cart) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /carts/{id}/items", h.AddItem)
	mux.HandleFunc("POST /carts/{id}/checkout", h.Checkout)
}

func (h *Cart) AddItem(w http.ResponseWriter, r *http.Request) {
	if _, err := devCustomerID(r); err != nil {
		http.Error(w, "development customer required", http.StatusBadRequest)
		return
	}
}

func (h *Cart) Checkout(w http.ResponseWriter, r *http.Request) {
	if _, err := devCustomerID(r); err != nil {
		http.Error(w, "development customer required", http.StatusBadRequest)
		return
	}
}
