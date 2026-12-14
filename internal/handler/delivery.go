package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

// devOperatorHeader supplies the stage-1 delivery operator id.
// It is a development-only mechanism and is not authentication.
const devOperatorHeader = "X-Dev-Operator-Id"

type Delivery struct {
	service *service.Delivery
}

func NewDelivery(service *service.Delivery) Delivery {
	return Delivery{service: service}
}

func (h Delivery) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders/{id}/delivery", h.Update)
	mux.HandleFunc("GET /orders/{id}/delivery", h.Get)
}

type deliveryRequest struct {
	Status domain.OrderStatus `json:"status"`
}

// POST /orders/{id}/delivery
func (h *Delivery) Update(w http.ResponseWriter, r *http.Request) {
	operator, ok := requireDevOperator(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req deliveryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	order, err := h.service.Update(operator, orderID, req.Status)
	if err != nil {
		writeDeliveryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newOrderResponse(order))
}

// GET /orders/{id}/delivery
func (h *Delivery) Get(w http.ResponseWriter, r *http.Request) {
	if !allowDeliveryRead(w, r) {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	order, err := h.service.Get(orderID)
	if err != nil {
		writeDeliveryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newOrderResponse(order))
}

func requireDevOperator(w http.ResponseWriter, r *http.Request) (domain.DevOperator, bool) {
	raw := r.Header.Get(devOperatorHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	operator := domain.SampleDevOperator()
	if err != nil || id != operator.ID {
		http.Error(w, "development operator required", http.StatusBadRequest)
		return domain.DevOperator{}, false
	}
	return operator, true
}

// allowDeliveryRead accepts the development operator or the development customer.
func allowDeliveryRead(w http.ResponseWriter, r *http.Request) bool {
	if devOperatorID(r) {
		return true
	}
	if _, err := devCustomerID(r); err == nil {
		return true
	}
	http.Error(w, "development operator or customer required", http.StatusBadRequest)
	return false
}

func devOperatorID(r *http.Request) bool {
	raw := r.Header.Get(devOperatorHeader)
	if raw == "" {
		return false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && id == domain.DevOperatorID
}

func writeDeliveryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrOrderNotFound):
		http.Error(w, "No order with this id", http.StatusNotFound)
	case errors.Is(err, domain.ErrStatusChangeNotAllowed):
		http.Error(w, "status change is not allowed", http.StatusConflict)
	case errors.Is(err, service.ErrNotDeliveryStatus):
		http.Error(w, "status is not a delivery status", http.StatusBadRequest)
	default:
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
