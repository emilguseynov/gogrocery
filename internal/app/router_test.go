package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gogrocery/internal/testutil"
)

func TestRouterSharesOrdersAcrossHandlers(t *testing.T) {
	runDeliveryFlow(t, NewRouter())
}

func TestPostgresPersistenceAfterReconnect(t *testing.T) {
	pool := testutil.NewTestPool(t)
	router := NewPostgresRouter(pool)
	runDeliveryFlow(t, router)

	snapshot := func(handler http.Handler) string {
		t.Helper()
		var data strings.Builder
		for _, path := range []string{"/carts/1", "/orders/1/payment", "/orders/1/delivery", "/stores/1/products"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("X-Dev-Customer-Id", "1")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
			}
			data.WriteString(rec.Body.String())
		}
		return data.String()
	}
	memory := NewRouter()
	runDeliveryFlow(t, memory)
	want := snapshot(memory)
	pool.Reset()
	after := snapshot(NewPostgresRouter(pool))
	if after != want {
		t.Fatalf("after reconnect, want %s got %s", want, after)
	}
}

func runDeliveryFlow(t *testing.T, router http.Handler) {
	t.Helper()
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
		// Leave a line in the cart to check persistence after checkout.
		{"/carts/1/items", customer, "1", `{"productId":2,"quantity":3}`, http.StatusOK},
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
