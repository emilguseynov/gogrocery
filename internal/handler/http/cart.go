package httphandler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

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

func (h Cart) Register(router *gin.Engine) {
	router.POST("/carts", h.Open)
	router.GET("/carts/:id", h.Get)
	router.HEAD("/carts/:id", h.Get)
	router.POST("/carts/:id/items", h.AddItem)
	router.PUT("/carts/:id/items/:productId", h.SetQuantity)
	router.DELETE("/carts/:id/items/:productId", h.RemoveItem)
	router.POST("/carts/:id/checkout", h.Checkout)
	router.POST("/orders/:id/processing", h.StartProcessing)
	router.POST("/orders/:id/fulfillment", h.Fulfill)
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
func (h *Cart) Open(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}

	var req openCartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}
	if req.StoreID <= 0 {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid store id")
		return
	}

	cart, err := h.service.Open(c.Request.Context(), customerID, req.StoreID)
	if err != nil {
		writeCartError(c, err)
		return
	}
	h.writeCartView(c, customerID, cart.ID)
}

// GET /carts/:id
func (h *Cart) Get(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	cartID, ok := pathID(c, "id")
	if !ok {
		return
	}
	h.writeCartView(c, customerID, cartID)
}

// POST /carts/:id/items
func (h *Cart) AddItem(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	cartID, ok := pathID(c, "id")
	if !ok {
		return
	}

	var req addItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	if _, err := h.service.AddItem(c.Request.Context(), customerID, cartID, req.ProductID, req.Quantity); err != nil {
		writeCartError(c, err)
		return
	}
	h.writeCartView(c, customerID, cartID)
}

// PUT /carts/:id/items/:productId
func (h *Cart) SetQuantity(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	cartID, ok := pathID(c, "id")
	if !ok {
		return
	}
	productID, ok := pathID(c, "productId")
	if !ok {
		return
	}

	var req setQuantityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	if _, err := h.service.SetQuantity(c.Request.Context(), customerID, cartID, productID, req.Quantity); err != nil {
		writeCartError(c, err)
		return
	}
	h.writeCartView(c, customerID, cartID)
}

// DELETE /carts/:id/items/:productId
func (h *Cart) RemoveItem(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	cartID, ok := pathID(c, "id")
	if !ok {
		return
	}
	productID, ok := pathID(c, "productId")
	if !ok {
		return
	}

	if _, err := h.service.RemoveItem(c.Request.Context(), customerID, cartID, productID); err != nil {
		writeCartError(c, err)
		return
	}
	h.writeCartView(c, customerID, cartID)
}

// POST /carts/:id/checkout
func (h *Cart) Checkout(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	cartID, ok := pathID(c, "id")
	if !ok {
		return
	}

	order, err := h.service.Checkout(c.Request.Context(), customerID, cartID)
	if err != nil {
		writeCartError(c, err)
		return
	}
	c.JSON(http.StatusCreated, newOrderResponse(order))
}

func (h *Cart) writeCartView(c *gin.Context, customerID, cartID int64) {
	view, err := h.service.View(c.Request.Context(), customerID, cartID)
	if err != nil {
		writeCartError(c, err)
		return
	}
	c.JSON(http.StatusOK, newCartResponse(view))
}

func writeCartError(c *gin.Context, err error) {
	var notOwned service.CartNotOwnedError
	var missingItem service.CartItemNotFoundError

	if writeTimeoutError(c, err) {
		return
	}

	switch {
	case errors.Is(err, repository.ErrCartNotFound), errors.As(err, &notOwned):
		writeError(c, http.StatusNotFound, errorCodeNotFound, "No cart with this id")
	case errors.Is(err, service.ErrStoreNotFound):
		writeError(c, http.StatusNotFound, errorCodeNotFound, "No store with this id")
	case errors.As(err, &missingItem):
		writeError(c, http.StatusNotFound, errorCodeNotFound, "no item with this product id")
	case errors.Is(err, service.ErrInvalidQuantity):
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "quantity must be positive")
	case errors.Is(err, service.ErrProductNotInStore):
		writeError(
			c,
			http.StatusBadRequest,
			errorCodeInvalidRequest,
			"product is not sold by this store",
		)
	case errors.Is(err, service.ErrEmptyCart):
		writeError(c, http.StatusConflict, errorCodeCartEmpty, "cart is empty")
	default:
		writeError(c, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
	}
}
