package httphandler

import (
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

func (h Catalog) Register(mux *http.ServeMux) {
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

func writeCatalogError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrStoreNotFound) {
		writeError(w, http.StatusNotFound, errorCodeNotFound, "No store with this id")
		return
	}
	writeError(w, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
}
