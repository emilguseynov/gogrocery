package httphandler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

type Delivery struct {
	service *service.Delivery
}

func NewDelivery(service *service.Delivery) Delivery {
	return Delivery{service: service}
}

func (h Delivery) Register(router *gin.Engine) {
	router.POST("/orders/:id/delivery", h.Update)
	router.GET("/orders/:id/delivery", h.Get)
	router.HEAD("/orders/:id/delivery", h.Get)
}

type deliveryRequest struct {
	Status domain.OrderStatus `json:"status"`
}

// POST /orders/:id/delivery
func (h *Delivery) Update(c *gin.Context) {
	operator, ok := requireDevOperator(c)
	if !ok {
		return
	}
	orderID, ok := pathID(c, "id")
	if !ok {
		return
	}

	var req deliveryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	order, err := h.service.Update(c.Request.Context(), operator, orderID, req.Status)
	if err != nil {
		writeDeliveryError(c, err)
		return
	}
	c.JSON(http.StatusOK, newOrderResponse(order))
}

// GET /orders/:id/delivery
func (h *Delivery) Get(c *gin.Context) {
	if !allowDeliveryRead(c) {
		return
	}
	orderID, ok := pathID(c, "id")
	if !ok {
		return
	}

	order, err := h.service.Get(c.Request.Context(), orderID)
	if err != nil {
		writeDeliveryError(c, err)
		return
	}
	c.JSON(http.StatusOK, newOrderResponse(order))
}

func writeDeliveryError(c *gin.Context, err error) {
	if writeTimeoutError(c, err) {
		return
	}
	switch {
	case errors.Is(err, repository.ErrOrderConflict):
		writeError(
			c,
			http.StatusConflict,
			errorCodeInvalidStatusChange,
			"order status changed concurrently",
		)
	case errors.Is(err, repository.ErrOrderNotFound):
		writeError(c, http.StatusNotFound, errorCodeNotFound, "No order with this id")
	case errors.Is(err, domain.ErrStatusChangeNotAllowed):
		writeError(
			c,
			http.StatusConflict,
			errorCodeInvalidStatusChange,
			"status change is not allowed",
		)
	case errors.Is(err, service.ErrNotDeliveryStatus):
		writeError(
			c,
			http.StatusBadRequest,
			errorCodeInvalidRequest,
			"status is not a delivery status",
		)
	default:
		writeError(c, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
	}
}
