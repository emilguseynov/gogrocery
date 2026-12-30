package httphandler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

type Payment struct {
	service *service.Payment
}

func NewPayment(service *service.Payment) Payment {
	return Payment{service: service}
}

func (h Payment) Register(router *gin.Engine) {
	router.POST("/orders/:id/payment", h.Pay)
	router.GET("/orders/:id/payment", h.Get)
	router.HEAD("/orders/:id/payment", h.Get)
	router.POST("/orders/:id/payment/refunds", h.Refund)
}

type payRequest struct {
	Succeed *bool `json:"succeed"`
}

type refundRequest struct {
	AmountCents int64 `json:"amountCents"`
}

type paymentTransactionResponse struct {
	Type        domain.PaymentTransactionType `json:"type"`
	AmountCents int64                         `json:"amountCents"`
}

type paymentResponse struct {
	ID           int64                        `json:"id"`
	OrderID      int64                        `json:"orderId"`
	AmountCents  int64                        `json:"amountCents"`
	Status       domain.PaymentStatus         `json:"status"`
	Transactions []paymentTransactionResponse `json:"transactions"`
}

func newPaymentResponse(payment domain.Payment) paymentResponse {
	txns := make([]paymentTransactionResponse, 0, len(payment.Transactions))
	for _, tx := range payment.Transactions {
		txns = append(txns, paymentTransactionResponse{
			Type:        tx.Type,
			AmountCents: tx.AmountCents,
		})
	}
	return paymentResponse{
		ID:           payment.ID,
		OrderID:      payment.OrderID,
		AmountCents:  payment.AmountCents,
		Status:       payment.Status,
		Transactions: txns,
	}
}

// POST /orders/:id/payment
func (h *Payment) Pay(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	orderID, ok := pathID(c, "id")
	if !ok {
		return
	}

	var req payRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Succeed == nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	payment, err := h.service.Pay(c.Request.Context(), customerID, orderID, *req.Succeed)
	if err != nil {
		writePaymentError(c, err)
		return
	}
	c.JSON(http.StatusCreated, newPaymentResponse(payment))
}

// GET /orders/:id/payment
func (h *Payment) Get(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	orderID, ok := pathID(c, "id")
	if !ok {
		return
	}

	payment, err := h.service.Get(c.Request.Context(), customerID, orderID)
	if err != nil {
		writePaymentError(c, err)
		return
	}
	c.JSON(http.StatusOK, newPaymentResponse(payment))
}

// POST /orders/:id/payment/refunds
func (h *Payment) Refund(c *gin.Context) {
	customerID, ok := requireDevCustomer(c)
	if !ok {
		return
	}
	orderID, ok := pathID(c, "id")
	if !ok {
		return
	}

	var req refundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	payment, err := h.service.Refund(c.Request.Context(), customerID, orderID, req.AmountCents)
	if err != nil {
		writePaymentError(c, err)
		return
	}
	c.JSON(http.StatusOK, newPaymentResponse(payment))
}

func writePaymentError(c *gin.Context, err error) {
	if writeTimeoutError(c, err) {
		return
	}

	switch {
	case errors.Is(err, repository.ErrPaymentExists):
		writeError(
			c,
			http.StatusConflict,
			errorCodeInvalidStatusChange,
			"payment already exists for this order",
		)
	case errors.Is(err, repository.ErrOrderConflict):
		writeError(
			c,
			http.StatusConflict,
			errorCodeInvalidStatusChange,
			"order status changed concurrently",
		)
	case errors.Is(err, repository.ErrOrderNotFound), errors.Is(err, service.ErrOrderNotOwned):
		writeError(c, http.StatusNotFound, errorCodeNotFound, "No order with this id")
	case errors.Is(err, repository.ErrPaymentNotFound):
		writeError(c, http.StatusNotFound, errorCodeNotFound, "No payment for this order")
	case errors.Is(err, service.ErrOrderNotConfirmed):
		writeError(c, http.StatusConflict, errorCodeInvalidStatusChange, "order is not confirmed")
	case errors.Is(err, domain.ErrRefundNotPositive):
		writeError(
			c,
			http.StatusBadRequest,
			errorCodeInvalidRequest,
			"refund amount must be positive",
		)
	case errors.Is(err, domain.ErrRefundExceedsCaptured):
		writeError(
			c,
			http.StatusConflict,
			errorCodeRefundExceedsCaptured,
			"refund exceeds captured amount",
		)
	default:
		writeError(c, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
	}
}
