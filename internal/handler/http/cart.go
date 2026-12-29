package httphandler

import (
	"encoding/json"
	"errors"
	"net/http"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

type Cart struct {
	service *service.Cart
}

func NewCart(service *service.Cart) Cart {
	return Cart{service: service}
}

func (h Cart) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /carts", h.Open)
	mux.HandleFunc("GET /carts/{id}", h.Get)
	mux.HandleFunc("POST /carts/{id}/items", h.AddItem)
	mux.HandleFunc("PUT /carts/{id}/items/{productId}", h.SetQuantity)
	mux.HandleFunc("DELETE /carts/{id}/items/{productId}", h.RemoveItem)
	mux.HandleFunc("POST /carts/{id}/checkout", h.Checkout)
	mux.HandleFunc("POST /orders/{id}/processing", h.StartProcessing)
	mux.HandleFunc("POST /orders/{id}/fulfillment", h.Fulfill)
}

type openCartRequest struct {
	StoreID int64 `json:"storeId"`
}

type addItemRequest struct {
	ProductID int64 `json:"productId"`
	Quantity  int64 `json:"quantity"`
}

type setQuantityRequest struct {
	Quantity int64 `json:"quantity"`
}

type cartLineResponse struct {
	ProductID  int64       `json:"productId"`
	Name       string      `json:"name"`
	Unit       domain.Unit `json:"unit"`
	Quantity   int64       `json:"quantity"`
	PriceCents int64       `json:"priceCents"`
	Available  bool        `json:"available"`
}

type cartResponse struct {
	ID         int64              `json:"id"`
	CustomerID int64              `json:"customerId"`
	StoreID    int64              `json:"storeId"`
	Items      []cartLineResponse `json:"items"`
	TotalCents int64              `json:"totalCents"`
}

func newCartResponse(view service.CartView) cartResponse {
	items := make([]cartLineResponse, 0, len(view.Items))
	for _, item := range view.Items {
		items = append(items, cartLineResponse{
			ProductID:  item.ProductID,
			Name:       item.Name,
			Unit:       item.Unit,
			Quantity:   item.Quantity,
			PriceCents: item.PriceCents,
			Available:  item.Available,
		})
	}
	return cartResponse{
		ID:         view.ID,
		CustomerID: view.CustomerID,
		StoreID:    view.StoreID,
		Items:      items,
		TotalCents: view.TotalCents,
	}
}

// POST /carts
func (h *Cart) Open(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}

	var req openCartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}
	if req.StoreID <= 0 {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid store id")
		return
	}

	cart, err := h.service.Open(r.Context(), customerID, req.StoreID)
	if err != nil {
		writeCartError(w, err)
		return
	}
	h.writeCartView(w, r, customerID, cart.ID)
}

// GET /carts/{id}
func (h *Cart) Get(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	cartID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	h.writeCartView(w, r, customerID, cartID)
}

// POST /carts/{id}/items
func (h *Cart) AddItem(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	cartID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req addItemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	if _, err := h.service.AddItem(r.Context(), customerID, cartID, req.ProductID, req.Quantity); err != nil {
		writeCartError(w, err)
		return
	}
	h.writeCartView(w, r, customerID, cartID)
}

// PUT /carts/{id}/items/{productId}
func (h *Cart) SetQuantity(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	cartID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	productID, ok := pathID(w, r, "productId")
	if !ok {
		return
	}

	var req setQuantityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	if _, err := h.service.SetQuantity(r.Context(), customerID, cartID, productID, req.Quantity); err != nil {
		writeCartError(w, err)
		return
	}
	h.writeCartView(w, r, customerID, cartID)
}

// DELETE /carts/{id}/items/{productId}
func (h *Cart) RemoveItem(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	cartID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	productID, ok := pathID(w, r, "productId")
	if !ok {
		return
	}

	if _, err := h.service.RemoveItem(r.Context(), customerID, cartID, productID); err != nil {
		writeCartError(w, err)
		return
	}
	h.writeCartView(w, r, customerID, cartID)
}

// POST /carts/{id}/checkout
func (h *Cart) Checkout(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	cartID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	order, err := h.service.Checkout(r.Context(), customerID, cartID)
	if err != nil {
		writeCartError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newOrderResponse(order))
}

func (h *Cart) writeCartView(w http.ResponseWriter, r *http.Request, customerID, cartID int64) {
	view, err := h.service.View(r.Context(), customerID, cartID)
	if err != nil {
		writeCartError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newCartResponse(view))
}

func writeCartError(w http.ResponseWriter, err error) {
	var notOwned service.CartNotOwnedError
	var missingItem service.CartItemNotFoundError

	switch {
	case errors.Is(err, repository.ErrCartNotFound), errors.As(err, &notOwned):
		writeError(w, http.StatusNotFound, errorCodeNotFound, "No cart with this id")
	case errors.Is(err, service.ErrStoreNotFound):
		writeError(w, http.StatusNotFound, errorCodeNotFound, "No store with this id")
	case errors.As(err, &missingItem):
		writeError(w, http.StatusNotFound, errorCodeNotFound, "no item with this product id")
	case errors.Is(err, service.ErrInvalidQuantity):
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "quantity must be positive")
	case errors.Is(err, service.ErrProductNotInStore):
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "product is not sold by this store")
	case errors.Is(err, service.ErrEmptyCart):
		writeError(w, http.StatusConflict, errorCodeCartEmpty, "cart is empty")
	default:
		writeError(w, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
	}
}
