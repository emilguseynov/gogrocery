package httphandler

import (
	"encoding/json"
	"errors"
	"net/http"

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

func (h Payment) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders/{id}/payment", h.Pay)
	mux.HandleFunc("GET /orders/{id}/payment", h.Get)
	mux.HandleFunc("POST /orders/{id}/payment/refunds", h.Refund)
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

// POST /orders/{id}/payment
func (h *Payment) Pay(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req payRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Succeed == nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	payment, err := h.service.Pay(r.Context(), customerID, orderID, *req.Succeed)
	if err != nil {
		writePaymentError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newPaymentResponse(payment))
}

// GET /orders/{id}/payment
func (h *Payment) Get(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	payment, err := h.service.Get(r.Context(), customerID, orderID)
	if err != nil {
		writePaymentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newPaymentResponse(payment))
}

// POST /orders/{id}/payment/refunds
func (h *Payment) Refund(w http.ResponseWriter, r *http.Request) {
	customerID, ok := requireDevCustomer(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req refundRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid request")
		return
	}

	payment, err := h.service.Refund(r.Context(), customerID, orderID, req.AmountCents)
	if err != nil {
		writePaymentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newPaymentResponse(payment))
}

func writePaymentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrPaymentExists):
		writeError(w, http.StatusConflict, errorCodeInvalidStatusChange, "payment already exists for this order")
	case errors.Is(err, repository.ErrOrderConflict):
		writeError(w, http.StatusConflict, errorCodeInvalidStatusChange, "order status changed concurrently")
	case errors.Is(err, repository.ErrOrderNotFound), errors.Is(err, service.ErrOrderNotOwned):
		writeError(w, http.StatusNotFound, errorCodeNotFound, "No order with this id")
	case errors.Is(err, repository.ErrPaymentNotFound):
		writeError(w, http.StatusNotFound, errorCodeNotFound, "No payment for this order")
	case errors.Is(err, service.ErrOrderNotConfirmed):
		writeError(w, http.StatusConflict, errorCodeInvalidStatusChange, "order is not confirmed")
	case errors.Is(err, domain.ErrRefundNotPositive):
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "refund amount must be positive")
	case errors.Is(err, domain.ErrRefundExceedsCaptured):
		writeError(w, http.StatusConflict, errorCodeRefundExceedsCaptured, "refund exceeds captured amount")
	default:
		writeError(w, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
	}
}
