package httphandler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"gogrocery/internal/domain"
	"gogrocery/internal/service"
)

type Catalog struct {
	service *service.Catalog
}

func NewCatalog(service *service.Catalog) Catalog {
	return Catalog{service: service}
}

func (h Catalog) Register(router *gin.Engine) {
	router.GET("/stores", h.ListStores)
	router.HEAD("/stores", h.ListStores)
	router.GET("/stores/:id", h.Store)
	router.HEAD("/stores/:id", h.Store)
	router.GET("/stores/:id/products", h.ListStoreProducts)
	router.HEAD("/stores/:id/products", h.ListStoreProducts)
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

func (h *Catalog) ListStores(c *gin.Context) {
	stores, err := h.service.ActiveStores(c.Request.Context())
	if err != nil {
		writeCatalogError(c, err)
		return
	}

	response := make([]storeResponse, 0, len(stores))

	for _, store := range stores {
		resp := newStoreResponse(store)
		response = append(response, resp)
	}

	c.JSON(http.StatusOK, response)
}

// GET stores/:id

func (h *Catalog) Store(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid id")
		return
	}

	store, err := h.service.Store(c.Request.Context(), id)
	if err != nil {
		writeCatalogError(c, err)
		return
	}

	response := newStoreResponse(store)

	c.JSON(http.StatusOK, response)
}

// GET stores/:id/products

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

func (h *Catalog) ListStoreProducts(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid id")
		return
	}

	products, err := h.service.StoreProducts(c.Request.Context(), id, c.Query("name"))
	if err != nil {
		writeCatalogError(c, err)
		return
	}

	response := make([]storeProductResponse, 0, len(products))

	for _, sp := range products {
		response = append(response, newStoreProductResponse(sp))
	}

	c.JSON(http.StatusOK, response)
}

func writeCatalogError(c *gin.Context, err error) {
	if writeTimeoutError(c, err) {
		return
	}
	if errors.Is(err, service.ErrStoreNotFound) {
		writeError(c, http.StatusNotFound, errorCodeNotFound, "No store with this id")
		return
	}
	writeError(c, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
}
