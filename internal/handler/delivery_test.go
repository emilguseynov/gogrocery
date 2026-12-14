package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

// POST /orders/{id}/delivery lets the development operator move a paid order
// to OUT_FOR_DELIVERY and then DELIVERED. GET returns the order with its
// status history to the operator or the customer.

const devOperatorHeaderName = "X-Dev-Operator-Id"

func TestDeliveryHTTP(t *testing.T) {
	mux, orders := newDeliveryMux()
	employeeID := strconv.FormatInt(domain.DevEmployeeID, 10)
	operatorID := strconv.FormatInt(domain.DevOperatorID, 10)
	outBody := `{"status":"OUT_FOR_DELIVERY"}`
	deliveredBody := `{"status":"DELIVERED"}`

	placed := placeHTTPOrder(t, mux, domain.SampleDevEmployee().StoreID)
	doDelivery(t, mux, http.MethodPost, placed.ID, devOperatorHeaderName, operatorID, outBody, http.StatusConflict)
	assertStoredHTTP(t, orders, placed.ID, domain.OrderPlaced, 1)

	unpaid := fulfillHTTP(t, mux, employeeID)
	doDelivery(t, mux, http.MethodPost, unpaid.ID, devOperatorHeaderName, operatorID, outBody, http.StatusConflict)
	doDelivery(t, mux, http.MethodPost, unpaid.ID, devOperatorHeaderName, operatorID, deliveredBody, http.StatusConflict)
	assertStoredHTTP(t, orders, unpaid.ID, domain.OrderConfirmed, 3)

	failed := fulfillHTTP(t, mux, employeeID)
	postPayment(t, mux, failed.ID, `{"succeed":false}`, http.StatusCreated, "")
	doDelivery(t, mux, http.MethodPost, failed.ID, devOperatorHeaderName, operatorID, outBody, http.StatusConflict)
	assertStoredHTTP(t, orders, failed.ID, domain.OrderPaymentFailed, 5)

	paid := fulfillHTTP(t, mux, employeeID)
	postPayment(t, mux, paid.ID, `{"succeed":true}`, http.StatusCreated, "")
	assertStoredHTTP(t, orders, paid.ID, domain.OrderReadyForDelivery, 5)

	// Only the development operator may update delivery.
	doDelivery(t, mux, http.MethodPost, paid.ID, "", "", outBody, http.StatusBadRequest)
	doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, employeeID, outBody, http.StatusBadRequest)
	doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, "1", outBody, http.StatusBadRequest)
	doDelivery(t, mux, http.MethodPost, paid.ID, devCustomerHeader, "1", outBody, http.StatusBadRequest)
	doDelivery(t, mux, http.MethodPost, paid.ID, devEmployeeHeader, employeeID, outBody, http.StatusBadRequest)
	assertStoredHTTP(t, orders, paid.ID, domain.OrderReadyForDelivery, 5)

	doDeliveryPath(t, mux, http.MethodPost, "/orders/abc/delivery", devOperatorHeaderName, operatorID, outBody, http.StatusBadRequest)
	doDeliveryPath(t, mux, http.MethodPost, "/orders/0/delivery", devOperatorHeaderName, operatorID, outBody, http.StatusBadRequest)
	doDelivery(t, mux, http.MethodPost, 99, devOperatorHeaderName, operatorID, outBody, http.StatusNotFound)
	for _, body := range []string{`{`, `{}`, `{"status":"FLYING"}`, `{"status":"CANCELLED"}`, `{"status":"READY_FOR_DELIVERY"}`, `{"status":"AWAITING_PAYMENT"}`} {
		doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, operatorID, body, http.StatusBadRequest)
	}
	assertStoredHTTP(t, orders, paid.ID, domain.OrderReadyForDelivery, 5)

	doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, operatorID, deliveredBody, http.StatusConflict)
	assertStoredHTTP(t, orders, paid.ID, domain.OrderReadyForDelivery, 5)

	rec := doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, operatorID, outBody, http.StatusOK)
	var out orderResponse
	decodeBody(t, rec, &out)
	assertDeliveryBody(t, out, paid.ID, domain.OrderReadyForDelivery, domain.OrderOutForDelivery, 6)
	if out.TotalCents != paid.TotalCents {
		t.Fatalf("total: got %d, want %d", out.TotalCents, paid.TotalCents)
	}
	assertStoredHTTP(t, orders, paid.ID, domain.OrderOutForDelivery, 6)
	doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, operatorID, outBody, http.StatusConflict)
	assertStoredHTTP(t, orders, paid.ID, domain.OrderOutForDelivery, 6)

	// The operator and the customer can both read the latest status.
	var seen orderResponse
	decodeBody(t, doDelivery(t, mux, http.MethodGet, paid.ID, devOperatorHeaderName, operatorID, "", http.StatusOK), &seen)
	assertDeliveryBody(t, seen, paid.ID, domain.OrderReadyForDelivery, domain.OrderOutForDelivery, 6)
	decodeBody(t, doDelivery(t, mux, http.MethodGet, paid.ID, devCustomerHeader, "1", "", http.StatusOK), &seen)
	assertDeliveryBody(t, seen, paid.ID, domain.OrderReadyForDelivery, domain.OrderOutForDelivery, 6)
	doDelivery(t, mux, http.MethodGet, paid.ID, "", "", "", http.StatusBadRequest)
	doDeliveryPath(t, mux, http.MethodGet, "/orders/abc/delivery", devOperatorHeaderName, operatorID, "", http.StatusBadRequest)
	doDelivery(t, mux, http.MethodGet, 99, devOperatorHeaderName, operatorID, "", http.StatusNotFound)
	assertStoredHTTP(t, orders, paid.ID, domain.OrderOutForDelivery, 6)

	rec = doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, operatorID, deliveredBody, http.StatusOK)
	var delivered orderResponse
	decodeBody(t, rec, &delivered)
	assertDeliveryBody(t, delivered, paid.ID, domain.OrderOutForDelivery, domain.OrderDelivered, 7)
	assertStoredHTTP(t, orders, paid.ID, domain.OrderDelivered, 7)

	doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, operatorID, deliveredBody, http.StatusConflict)
	doDelivery(t, mux, http.MethodPost, paid.ID, devOperatorHeaderName, operatorID, outBody, http.StatusConflict)
	assertStoredHTTP(t, orders, paid.ID, domain.OrderDelivered, 7)

	decodeBody(t, doDelivery(t, mux, http.MethodGet, paid.ID, devCustomerHeader, "1", "", http.StatusOK), &seen)
	assertDeliveryBody(t, seen, paid.ID, domain.OrderOutForDelivery, domain.OrderDelivered, 7)
}

func newDeliveryMux() (*http.ServeMux, *repository.OrderMemory) {
	catalog := service.NewCatalog(repository.NewSampleCatalog())
	orders := repository.NewOrderMemory()
	cartService := service.NewCart(repository.NewCartMemory(), orders, &catalog)
	payService := service.NewPayment(repository.NewPaymentMemory(), orders)
	deliveryService := service.NewDelivery(orders)
	mux := http.NewServeMux()
	NewCart(&cartService).Register(mux)
	NewPayment(&payService).Register(mux)
	NewDelivery(&deliveryService).Register(mux)
	return mux, orders
}

func doDelivery(t *testing.T, mux *http.ServeMux, method string, orderID int64, header, value, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	return doDeliveryPath(t, mux, method, "/orders/"+itoa(orderID)+"/delivery", header, value, body, want)
}

// doDeliveryPath sends at most the one identity header it is given.
func doDeliveryPath(t *testing.T, mux *http.ServeMux, method, path, header, value, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if header != "" {
		req.Header.Set(header, value)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s with %s=%q body %s: got %d %q, want %d", method, path, header, value, body, rec.Code, rec.Body.String(), want)
	}
	return rec
}

func assertStoredHTTP(t *testing.T, orders *repository.OrderMemory, orderID int64, status domain.OrderStatus, changes int) {
	t.Helper()
	got := storedOrder(t, orders, orderID)
	if got.Status != status || len(got.StatusChanges) != changes {
		t.Fatalf("order %d: got %s with %d changes, want %s with %d: %+v", orderID, got.Status, len(got.StatusChanges), status, changes, got.StatusChanges)
	}
}

func assertDeliveryBody(t *testing.T, body orderResponse, orderID int64, from, to domain.OrderStatus, changes int) {
	t.Helper()
	operator := strconv.FormatInt(domain.DevOperatorID, 10)
	if body.ID != orderID || body.Status != to || len(body.StatusChanges) != changes {
		t.Fatalf("order: %+v, want id %d status %s with %d changes", body, orderID, to, changes)
	}
	last := body.StatusChanges[changes-1]
	if last.From != from || last.To != to || last.Actor != operator {
		t.Fatalf("last change: %+v, want %s to %s by %s", last, from, to, operator)
	}
}
