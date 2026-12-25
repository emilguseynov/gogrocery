package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouterSharesOrdersAcrossHandlers(t *testing.T) {
	router := NewRouter()
	const (
		customer = "X-Dev-Customer-Id"
		employee = "X-Dev-Employee-Id"
		operator = "X-Dev-Operator-Id"
	)
	steps := []struct {
		path, header, id, body string
		status                 int
	}{
		{"/carts", customer, "1", `{"storeId":1}`, http.StatusOK},
		{"/carts/1/items", customer, "1", `{"productId":1,"quantity":2}`, http.StatusOK},
		{"/carts/1/checkout", customer, "1", "", http.StatusCreated},
		{"/orders/1/processing", employee, "2", "", http.StatusOK},
		{"/orders/1/fulfillment", employee, "2", "", http.StatusOK},
		{"/orders/1/payment", customer, "1", `{"succeed":true}`, http.StatusCreated},
		{"/orders/1/delivery", operator, "3", `{"status":"OUT_FOR_DELIVERY"}`, http.StatusOK},
		{"/orders/1/delivery", operator, "3", `{"status":"DELIVERED"}`, http.StatusOK},
	}
	for _, step := range steps {
		req := httptest.NewRequest(http.MethodPost, step.path, strings.NewReader(step.body))
		req.Header.Set(step.header, step.id)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != step.status {
			t.Fatalf("POST %s got %d, want %d. Response %s", step.path, rec.Code, step.status, rec.Body)
		}
	}
}

func TestRouterHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	NewRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("GET /healthz got %d %q, want 200 with status ok", rec.Code, rec.Body)
	}
}
