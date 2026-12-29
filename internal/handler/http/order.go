package httphandler

import (
	"errors"
	"net/http"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

type orderItemResponse struct {
	ProductID         int64       `json:"productId"`
	Name              string      `json:"name"`
	Unit              domain.Unit `json:"unit"`
	Quantity          int64       `json:"quantity"`
	FulfilledQuantity int64       `json:"fulfilledQuantity"`
	PriceCents        int64       `json:"priceCents"`
}

type orderStatusChangeResponse struct {
	From  domain.OrderStatus `json:"from"`
	To    domain.OrderStatus `json:"to"`
	Actor string             `json:"actor"`
}

type orderResponse struct {
	ID            int64                       `json:"id"`
	CustomerID    int64                       `json:"customerId"`
	StoreID       int64                       `json:"storeId"`
	Status        domain.OrderStatus          `json:"status"`
	Items         []orderItemResponse         `json:"items"`
	TotalCents    int64                       `json:"totalCents"`
	StatusChanges []orderStatusChangeResponse `json:"statusChanges"`
}

func newOrderResponse(order domain.Order) orderResponse {
	items := make([]orderItemResponse, 0, len(order.Items))
	for _, item := range order.Items {
		items = append(items, orderItemResponse{
			ProductID:         item.ProductID,
			Name:              item.Name,
			Unit:              item.Unit,
			Quantity:          item.Quantity,
			FulfilledQuantity: item.FulfilledQuantity,
			PriceCents:        item.PriceCents,
		})
	}
	changes := make([]orderStatusChangeResponse, 0, len(order.StatusChanges))
	for _, change := range order.StatusChanges {
		changes = append(changes, orderStatusChangeResponse{
			From:  change.From,
			To:    change.To,
			Actor: change.Actor,
		})
	}
	return orderResponse{
		ID:            order.ID,
		CustomerID:    order.CustomerID,
		StoreID:       order.StoreID,
		Status:        order.Status,
		Items:         items,
		TotalCents:    order.TotalCents,
		StatusChanges: changes,
	}
}

// POST /orders/{id}/processing
func (h *Cart) StartProcessing(w http.ResponseWriter, r *http.Request) {
	employee, ok := requireDevEmployee(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	order, err := h.service.StartProcessing(r.Context(), employee, orderID)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newOrderResponse(order))
}

// POST /orders/{id}/fulfillment
func (h *Cart) Fulfill(w http.ResponseWriter, r *http.Request) {
	employee, ok := requireDevEmployee(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	order, err := h.service.Fulfill(r.Context(), employee, orderID)
	if err != nil {
		writeOrderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newOrderResponse(order))
}

func writeOrderError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrOrderConflict):
		writeError(w, http.StatusConflict, errorCodeInvalidStatusChange, "order status changed concurrently")
	case errors.Is(err, repository.ErrOrderNotFound), errors.Is(err, service.ErrOrderNotAtStore):
		writeError(w, http.StatusNotFound, errorCodeNotFound, "No order with this id")
	case errors.Is(err, domain.ErrStatusChangeNotAllowed):
		writeError(w, http.StatusConflict, errorCodeInvalidStatusChange, "order is not placed")
	case errors.Is(err, service.ErrNothingToFulfill):
		writeError(w, http.StatusConflict, errorCodeNothingToFulfill, "nothing to fulfill")
	default:
		writeError(w, http.StatusInternalServerError, errorCodeInternal, errorMessageInternal)
	}
}
