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

// POST /orders/{id}/payment selects a successful or failed payment for the
// fulfilled order total. GET reads it back. A refund above the captured
// amount is rejected and leaves the order status alone.

func TestPaymentHTTP(t *testing.T) {
	mux, orders := newPaymentMux()
	employeeID := strconv.FormatInt(domain.DevEmployeeID, 10)

	placed := placeHTTPOrder(t, mux, domain.SampleDevEmployee().StoreID)
	postPayment(t, mux, placed.ID, `{"succeed":true}`, http.StatusConflict, codeInvalidStatusChange)
	if got := storedOrder(t, orders, placed.ID); got.Status != domain.OrderPlaced || len(got.StatusChanges) != 1 {
		t.Fatalf("unconfirmed pay changed the order: %+v", got)
	}

	success := fulfillHTTP(t, mux, employeeID)
	failure := fulfillHTTP(t, mux, employeeID)
	if success.TotalCents != 258 || failure.TotalCents != 258 || success.ID == failure.ID {
		t.Fatalf("orders: success %+v failure %+v", success, failure)
	}

	missingCustomer := httptest.NewRequest(http.MethodPost, "/orders/"+itoa(success.ID)+"/payment", bytes.NewBufferString(`{"succeed":true}`))
	missingRec := httptest.NewRecorder()
	mux.ServeHTTP(missingRec, missingCustomer)
	assertErrorBody(t, missingRec, http.StatusBadRequest, codeInvalidRequest)

	postPayment(t, mux, 0, `{"succeed":true}`, http.StatusBadRequest, codeInvalidRequest)
	doJSON(t, mux, http.MethodPost, "/orders/abc/payment", `{"succeed":true}`, http.StatusBadRequest)
	postPayment(t, mux, 99, `{"succeed":true}`, http.StatusNotFound, codeNotFound)
	postPayment(t, mux, success.ID, `{`, http.StatusBadRequest, codeInvalidRequest)
	postPayment(t, mux, success.ID, `{}`, http.StatusBadRequest, codeInvalidRequest)
	if got := storedOrder(t, orders, success.ID); got.Status != domain.OrderConfirmed || len(got.StatusChanges) != 3 {
		t.Fatalf("rejected pay changed the order: %+v", got)
	}

	getMissing := doJSON(t, mux, http.MethodGet, "/orders/"+itoa(success.ID)+"/payment", "", http.StatusNotFound)
	assertErrorBody(t, getMissing, http.StatusNotFound, codeNotFound)
	getOrder := doJSON(t, mux, http.MethodGet, "/orders/99/payment", "", http.StatusNotFound)
	assertErrorBody(t, getOrder, http.StatusNotFound, codeNotFound)

	rec := postPayment(t, mux, success.ID, `{"succeed":true}`, http.StatusCreated, "")
	var paid paymentBody
	decodeBody(t, rec, &paid)
	assertPaymentBody(t, paid, success.ID, success.TotalCents, domain.PaymentSucceeded)
	assertPaymentTx(t, paid.Transactions, paymentTxnBody{Type: domain.PaymentCapture, AmountCents: success.TotalCents})
	stored := storedOrder(t, orders, success.ID)
	if stored.Status != domain.OrderReadyForDelivery || stored.Status == domain.OrderCancelled || stored.Status == domain.OrderPaymentFailed || stored.TotalCents != success.TotalCents {
		t.Fatalf("paid order: %+v", stored)
	}
	if string(paid.Status) == string(stored.Status) || len(stored.StatusChanges) != 5 {
		t.Fatalf("payment %s order %+v", paid.Status, stored)
	}

	viewed := doJSON(t, mux, http.MethodGet, "/orders/"+itoa(success.ID)+"/payment", "", http.StatusOK)
	var seen paymentBody
	decodeBody(t, viewed, &seen)
	assertSamePaymentHTTP(t, seen, paid)
	if got := storedOrder(t, orders, success.ID); got.Status != domain.OrderReadyForDelivery || len(got.StatusChanges) != 5 {
		t.Fatalf("get changed the order: %+v", got)
	}

	postPayment(t, mux, success.ID, `{"succeed":false}`, http.StatusConflict, codeInvalidStatusChange)
	if got := storedOrder(t, orders, success.ID); got.Status != domain.OrderReadyForDelivery || len(got.StatusChanges) != 5 {
		t.Fatalf("second pay changed the order: %+v", got)
	}

	rec = postPayment(t, mux, failure.ID, `{"succeed":false}`, http.StatusCreated, "")
	var failed paymentBody
	decodeBody(t, rec, &failed)
	assertPaymentBody(t, failed, failure.ID, failure.TotalCents, domain.PaymentFailed)
	if len(failed.Transactions) != 0 {
		t.Fatalf("failed payment transactions: %+v", failed.Transactions)
	}
	stored = storedOrder(t, orders, failure.ID)
	if stored.Status == domain.OrderCancelled || stored.Status != domain.OrderPaymentFailed || stored.TotalCents != failure.TotalCents {
		t.Fatalf("failed order: %+v", stored)
	}
	if string(failed.Status) == string(stored.Status) || len(stored.StatusChanges) != 5 {
		t.Fatalf("payment %s order %+v", failed.Status, stored)
	}
	if failed.ID == paid.ID {
		t.Fatalf("payment ids: success %d failure %d", paid.ID, failed.ID)
	}

	viewed = doJSON(t, mux, http.MethodGet, "/orders/"+itoa(failure.ID)+"/payment", "", http.StatusOK)
	decodeBody(t, viewed, &seen)
	assertSamePaymentHTTP(t, seen, failed)
	if got := storedOrder(t, orders, failure.ID); got.Status != domain.OrderPaymentFailed || len(got.StatusChanges) != 5 {
		t.Fatalf("get changed the failed order: %+v", got)
	}

	const partial int64 = 100
	refundRec := doJSON(t, mux, http.MethodPost, "/orders/"+itoa(success.ID)+"/payment/refunds", `{"amountCents":100}`, http.StatusOK)
	var refunded paymentBody
	decodeBody(t, refundRec, &refunded)
	assertPaymentBody(t, refunded, success.ID, success.TotalCents, domain.PaymentSucceeded)
	assertPaymentTx(t, refunded.Transactions,
		paymentTxnBody{Type: domain.PaymentCapture, AmountCents: success.TotalCents},
		paymentTxnBody{Type: domain.PaymentRefund, AmountCents: partial},
	)
	if got := storedOrder(t, orders, success.ID); got.Status != domain.OrderReadyForDelivery || len(got.StatusChanges) != 5 {
		t.Fatalf("refund changed the order: %+v", got)
	}

	for _, body := range []string{`{"amountCents":0}`, `{"amountCents":-100}`, `{}`} {
		bad := doJSON(t, mux, http.MethodPost, "/orders/"+itoa(success.ID)+"/payment/refunds", body, http.StatusBadRequest)
		assertErrorBody(t, bad, http.StatusBadRequest, codeInvalidRequest)
		viewed = doJSON(t, mux, http.MethodGet, "/orders/"+itoa(success.ID)+"/payment", "", http.StatusOK)
		decodeBody(t, viewed, &seen)
		assertSamePaymentHTTP(t, seen, refunded)
		if got := storedOrder(t, orders, success.ID); got.Status != domain.OrderReadyForDelivery || len(got.StatusChanges) != 5 {
			t.Fatalf("refund %s changed the order: %+v", body, got)
		}
	}

	over := doJSON(t, mux, http.MethodPost, "/orders/"+itoa(success.ID)+"/payment/refunds", `{"amountCents":1000}`, http.StatusConflict)
	assertErrorBody(t, over, http.StatusConflict, codeRefundExceedsCaptured)
	viewed = doJSON(t, mux, http.MethodGet, "/orders/"+itoa(success.ID)+"/payment", "", http.StatusOK)
	decodeBody(t, viewed, &seen)
	assertSamePaymentHTTP(t, seen, refunded)
	if got := storedOrder(t, orders, success.ID); got.Status != domain.OrderReadyForDelivery || len(got.StatusChanges) != 5 {
		t.Fatalf("over refund changed the order: %+v", got)
	}

	failedRefund := doJSON(t, mux, http.MethodPost, "/orders/"+itoa(failure.ID)+"/payment/refunds", `{"amountCents":258}`, http.StatusConflict)
	assertErrorBody(t, failedRefund, http.StatusConflict, codeRefundExceedsCaptured)
	if got := storedOrder(t, orders, failure.ID); got.Status != domain.OrderPaymentFailed || got.Status == domain.OrderCancelled {
		t.Fatalf("refund changed the failed order: %+v", got)
	}
}

type paymentBody struct {
	ID           int64                `json:"id"`
	OrderID      int64                `json:"orderId"`
	AmountCents  int64                `json:"amountCents"`
	Status       domain.PaymentStatus `json:"status"`
	Transactions []paymentTxnBody     `json:"transactions"`
}

type paymentTxnBody struct {
	Type        domain.PaymentTransactionType `json:"type"`
	AmountCents int64                         `json:"amountCents"`
}

func newPaymentMux() (*http.ServeMux, *repository.OrderMemory) {
	catalog := service.NewCatalog(repository.NewSampleCatalog())
	orders := repository.NewOrderMemory()
	cartService := service.NewCart(repository.NewCartMemory(), orders, &catalog)
	payService := service.NewPayment(repository.NewPaymentMemory(), orders)
	mux := http.NewServeMux()
	NewCart(&cartService).Register(mux)
	NewPayment(&payService).Register(mux)
	return mux, orders
}

func fulfillHTTP(t *testing.T, mux *http.ServeMux, employeeID string) orderResponse {
	t.Helper()
	order := placeHTTPOrder(t, mux, domain.SampleDevEmployee().StoreID)
	postProcessing(t, mux, "/orders/"+itoa(order.ID)+"/processing", employeeID, http.StatusOK, "")
	rec := postProcessing(t, mux, "/orders/"+itoa(order.ID)+"/fulfillment", employeeID, http.StatusOK, "")
	var body orderResponse
	decodeBody(t, rec, &body)
	if body.ID != order.ID || body.Status != domain.OrderConfirmed || body.TotalCents <= 0 {
		t.Fatalf("fulfilled: %+v", body)
	}
	return body
}

// postPayment checks the JSON error code when wantCode is set.
func postPayment(t *testing.T, mux *http.ServeMux, orderID int64, body string, want int, wantCode string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/orders/" + itoa(orderID) + "/payment"
	if orderID == 0 {
		path = "/orders/0/payment"
	}
	rec := doJSON(t, mux, http.MethodPost, path, body, want)
	if wantCode != "" {
		assertErrorBody(t, rec, want, wantCode)
	}
	return rec
}

func assertPaymentBody(t *testing.T, body paymentBody, orderID, amount int64, status domain.PaymentStatus) {
	t.Helper()
	if body.ID == 0 || body.OrderID != orderID || body.AmountCents != amount || body.Status != status {
		t.Fatalf("payment: %+v, want order %d amount %d status %s", body, orderID, amount, status)
	}
}

func assertSamePaymentHTTP(t *testing.T, got, want paymentBody) {
	t.Helper()
	if got.ID != want.ID {
		t.Fatalf("id: got %d, want %d", got.ID, want.ID)
	}
	assertPaymentBody(t, got, want.OrderID, want.AmountCents, want.Status)
	assertPaymentTx(t, got.Transactions, want.Transactions...)
}

func assertPaymentTx(t *testing.T, got []paymentTxnBody, want ...paymentTxnBody) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("transactions: got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("transaction %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}
