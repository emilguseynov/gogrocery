package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

func TestCartHTTPFlow(t *testing.T) {
	mux := newCartMux()

	opened := doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":2}`, http.StatusOK)
	var cart cartResponse
	decodeBody(t, opened, &cart)
	if cart.ID == 0 || cart.CustomerID != domain.DevCustomerID || cart.StoreID != 2 {
		t.Fatalf("opened cart: %+v", cart)
	}
	if len(cart.Items) != 0 || cart.TotalCents != 0 {
		t.Fatalf("empty cart: %+v", cart)
	}

	again := doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":2}`, http.StatusOK)
	var same cartResponse
	decodeBody(t, again, &same)
	if same.ID != cart.ID {
		t.Fatalf("second open id: got %d, want %d", same.ID, cart.ID)
	}

	added := doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/items", `{"productId":1,"quantity":2}`, http.StatusOK)
	decodeBody(t, added, &cart)
	if len(cart.Items) != 1 || cart.Items[0].Name != "Banana" || cart.Items[0].PriceCents != 149 || cart.TotalCents != 298 {
		t.Fatalf("after add: %+v", cart)
	}

	viewed := doJSON(t, mux, http.MethodGet, "/carts/"+itoa(cart.ID), "", http.StatusOK)
	decodeBody(t, viewed, &cart)
	if cart.Items[0].Quantity != 2 || cart.Items[0].Unit != domain.UnitKG || !cart.Items[0].Available {
		t.Fatalf("view: %+v", cart)
	}

	updated := doJSON(t, mux, http.MethodPut, "/carts/"+itoa(cart.ID)+"/items/1", `{"quantity":4}`, http.StatusOK)
	decodeBody(t, updated, &cart)
	if cart.Items[0].Quantity != 4 || cart.TotalCents != 596 {
		t.Fatalf("after quantity: %+v", cart)
	}

	// Eggs are not sold by store 2.
	rec := doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/items", `{"productId":3,"quantity":1}`, http.StatusBadRequest)
	if rec.Body.String() != "product is not sold by this store\n" {
		t.Fatalf("other store product: %q", rec.Body.String())
	}

	doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/items", `{"productId":1,"quantity":0}`, http.StatusBadRequest)
	doJSON(t, mux, http.MethodPut, "/carts/"+itoa(cart.ID)+"/items/2", `{"quantity":1}`, http.StatusNotFound)

	removed := doJSON(t, mux, http.MethodDelete, "/carts/"+itoa(cart.ID)+"/items/1", "", http.StatusOK)
	decodeBody(t, removed, &cart)
	if len(cart.Items) != 0 {
		t.Fatalf("after remove: %+v", cart)
	}

	doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/checkout", "", http.StatusConflict)

	doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/items", `{"productId":1,"quantity":2}`, http.StatusOK)
	checkedOut := doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/checkout", "", http.StatusCreated)
	var order orderResponse
	decodeBody(t, checkedOut, &order)
	if order.ID == 0 || order.Status != domain.OrderPlaced || order.TotalCents != 298 {
		t.Fatalf("order: %+v", order)
	}
	if len(order.Items) != 1 || order.Items[0].Name != "Banana" || order.Items[0].PriceCents != 149 || order.Items[0].Quantity != 2 {
		t.Fatalf("order item: %+v", order.Items)
	}

	cleared := doJSON(t, mux, http.MethodGet, "/carts/"+itoa(cart.ID), "", http.StatusOK)
	decodeBody(t, cleared, &cart)
	if len(cart.Items) != 0 {
		t.Fatalf("cart after checkout: %+v", cart)
	}

	reopened := doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":2}`, http.StatusOK)
	decodeBody(t, reopened, &same)
	if same.ID != cart.ID {
		t.Fatalf("open after checkout id: got %d, want %d", same.ID, cart.ID)
	}
}

func TestCartHTTPErrors(t *testing.T) {
	mux := newCartMux()

	req := httptest.NewRequest(http.MethodPost, "/carts", bytes.NewBufferString(`{"storeId":1}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing customer: got %d", rec.Code)
	}

	doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":3}`, http.StatusNotFound)
	doJSON(t, mux, http.MethodGet, "/carts/99", "", http.StatusNotFound)
	doJSON(t, mux, http.MethodGet, "/carts/abc", "", http.StatusBadRequest)
}

func newCartMux() *http.ServeMux {
	catalog := service.NewCatalog(repository.NewSampleCatalog())
	cartService := service.NewCart(repository.NewCartMemory(), repository.NewOrderMemory(), &catalog)
	h := NewCart(&cartService)
	mux := http.NewServeMux()
	h.Register(mux)
	return mux
}

func doJSON(t *testing.T, mux *http.ServeMux, method, path, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	rec, err := doJSONErr(mux, method, path, body)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Code != want {
		t.Fatalf("%s %s: got %d %q, want %d", method, path, rec.Code, rec.Body.String(), want)
	}
	return rec
}

func doJSONErr(mux *http.ServeMux, method, path, body string) (*httptest.ResponseRecorder, error) {
	var reader *bytes.Buffer
	if body == "" {
		reader = bytes.NewBuffer(nil)
	} else {
		reader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set(devCustomerHeader, "1")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec, nil
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder, dest any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), dest); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}
