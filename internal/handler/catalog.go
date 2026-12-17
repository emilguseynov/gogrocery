package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"gogrocery/internal/domain"
	"gogrocery/internal/service"
)

type Catalog struct {
	service *service.Catalog
}

func NewCatalog(service *service.Catalog) Catalog {
	return Catalog{service: service}
}

func (h *Catalog) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /stores", h.ListStores)
	mux.HandleFunc("GET /stores/{id}", h.Store)
	mux.HandleFunc("GET /stores/{id}/products", h.ListStoreProducts)
}

// GET stores

type storeResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func newStoreResponse(store domain.Store) storeResponse {
	return storeResponse{
		ID:   store.ID,
		Name: store.Name,
	}
}

func (h *Catalog) ListStores(w http.ResponseWriter, r *http.Request) {
	stores, err := h.service.ActiveStores(r.Context())
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	response := make([]storeResponse, 0, len(stores))

	for _, store := range stores {
		resp := newStoreResponse(store)
		response = append(response, resp)
	}

	writeJSON(w, http.StatusOK, response)
}

// GET stores/{id}

func (h *Catalog) Store(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid id")
		return
	}

	store, err := h.service.Store(r.Context(), id)
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	response := newStoreResponse(store)

	writeJSON(w, http.StatusOK, response)
}

// GET stores/{id}/products

type storeProductResponse struct {
	ID         int64       `json:"id"`
	Name       string      `json:"name"`
	Category   string      `json:"category"`
	Unit       domain.Unit `json:"unit"`
	PriceCents int64       `json:"priceCents"`
	Available  bool        `json:"available"`
}

func newStoreProductResponse(storeProduct service.StoreProduct) storeProductResponse {
	return storeProductResponse{
		ID:         storeProduct.ID,
		Name:       storeProduct.Name,
		Category:   storeProduct.Category,
		Unit:       storeProduct.Unit,
		PriceCents: storeProduct.PriceCents,
		Available:  storeProduct.Available,
	}
}

func (h *Catalog) ListStoreProducts(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid id")
		return
	}

	products, err := h.service.StoreProducts(r.Context(), id, r.URL.Query().Get("name"))
	if err != nil {
		writeCatalogError(w, err)
		return
	}

	response := make([]storeProductResponse, 0, len(products))

	for _, sp := range products {
		response = append(response, newStoreProductResponse(sp))
	}

	writeJSON(w, http.StatusOK, response)
}

// Helper function

const (
	errorCodeInvalidRequest        = "invalid_request"
	errorCodeNotFound              = "not_found"
	errorCodeCartEmpty             = "cart_empty"
	errorCodeInvalidStatusChange   = "invalid_status_change"
	errorCodeNothingToFulfill      = "nothing_to_fulfill"
	errorCodeRefundExceedsCaptured = "refund_exceeds_captured"
	errorCodeInternal              = "internal"
)

// errorMessageInternal is the only text a 500 response may carry.
const errorMessageInternal = "internal error"

// httpError is the only JSON shape an error response may have.
type httpError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeCatalogError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrStoreNotFound) {
		writeError(w, http.StatusNotFound, errorCodeNotFound, "No store with this id")
		return
	}
	writeError(w, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
}

// writeError sends {"code":"...","message":"..."} and nothing else.
// message is a fixed phrase. Callers must not pass err.Error().
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, httpError{Code: code, Message: message})
}
