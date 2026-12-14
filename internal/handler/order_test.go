package handler

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

func TestStartProcessingHTTP(t *testing.T) {
	mux, orders := newProcessingMux()
	employee := domain.SampleDevEmployee()
	employeeID := strconv.FormatInt(domain.DevEmployeeID, 10)

	own := placeHTTPOrder(t, mux, employee.StoreID)
	// Store 2 is Riverside Market, not the sample employee's store.
	foreign := placeHTTPOrder(t, mux, 2)

	completed, err := orders.Create(domain.Order{
		CustomerID: domain.DevCustomerID,
		StoreID:    employee.StoreID,
		Status:     domain.OrderDelivered,
		TotalCents: 100,
	})
	if err != nil {
		t.Fatal(err)
	}

	postProcessing(t, mux, "/orders/"+itoa(own.ID)+"/processing", "", http.StatusBadRequest, "development employee required\n")
	postProcessing(t, mux, "/orders/"+itoa(own.ID)+"/processing", strconv.FormatInt(domain.DevEmployeeID+1, 10), http.StatusBadRequest, "development employee required\n")
	if got := storedOrder(t, orders, own.ID); got.Status != domain.OrderPlaced || len(got.StatusChanges) != 1 {
		t.Fatalf("rejected employee changed the order: %+v", got)
	}

	postProcessing(t, mux, "/orders/abc/processing", employeeID, http.StatusBadRequest, "invalid id\n")
	postProcessing(t, mux, "/orders/99/processing", employeeID, http.StatusNotFound, "No order with this id\n")
	postProcessing(t, mux, "/orders/"+itoa(foreign.ID)+"/processing", employeeID, http.StatusNotFound, "No order with this id\n")
	if got := storedOrder(t, orders, foreign.ID); got.Status != domain.OrderPlaced || len(got.StatusChanges) != 1 {
		t.Fatalf("other store was changed: %+v", got)
	}

	rec := postProcessing(t, mux, "/orders/"+itoa(own.ID)+"/processing", employeeID, http.StatusOK, "")
	var body startedOrder
	decodeBody(t, rec, &body)
	if body.ID != own.ID || body.CustomerID != domain.DevCustomerID || body.StoreID != employee.StoreID || body.Status != domain.OrderStoreProcessing || body.TotalCents != own.TotalCents {
		t.Fatalf("response: %+v", body)
	}
	if len(body.StatusChanges) != 2 {
		t.Fatalf("response history: %+v", body.StatusChanges)
	}
	last := body.StatusChanges[1]
	if last.From != domain.OrderPlaced || last.To != domain.OrderStoreProcessing || last.Actor != employeeID {
		t.Fatalf("response last change: %+v", last)
	}
	if got := storedOrder(t, orders, own.ID); got.Status != domain.OrderStoreProcessing || len(got.StatusChanges) != 2 || got.StatusChanges[1].Actor != employeeID {
		t.Fatalf("stored: %+v", got)
	}

	// Already STORE_PROCESSING, so the order is no longer PLACED.
	postProcessing(t, mux, "/orders/"+itoa(own.ID)+"/processing", employeeID, http.StatusConflict, "order is not placed\n")
	if got := storedOrder(t, orders, own.ID); got.Status != domain.OrderStoreProcessing || len(got.StatusChanges) != 2 {
		t.Fatalf("second start changed the order: %+v", got)
	}

	postProcessing(t, mux, "/orders/"+itoa(completed.ID)+"/processing", employeeID, http.StatusConflict, "order is not placed\n")
	if got := storedOrder(t, orders, completed.ID); got.Status != domain.OrderDelivered || len(got.StatusChanges) != 0 {
		t.Fatalf("delivered was changed: %+v", got)
	}
}

type startedOrder struct {
	ID            int64              `json:"id"`
	CustomerID    int64              `json:"customerId"`
	StoreID       int64              `json:"storeId"`
	Status        domain.OrderStatus `json:"status"`
	TotalCents    int64              `json:"totalCents"`
	StatusChanges []statusChangeBody `json:"statusChanges"`
}

type statusChangeBody struct {
	From  domain.OrderStatus `json:"from"`
	To    domain.OrderStatus `json:"to"`
	Actor string             `json:"actor"`
}

func placeHTTPOrder(t *testing.T, mux *http.ServeMux, storeID int64) orderResponse {
	t.Helper()
	opened := doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":`+itoa(storeID)+`}`, http.StatusOK)
	var cart cartResponse
	decodeBody(t, opened, &cart)
	doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/items", `{"productId":1,"quantity":2}`, http.StatusOK)
	checked := doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/checkout", "", http.StatusCreated)
	var order orderResponse
	decodeBody(t, checked, &order)
	if order.Status != domain.OrderPlaced || order.StoreID != storeID {
		t.Fatalf("placed: %+v", order)
	}
	return order
}

// newProcessingMux registers only the cart handler. Start-processing is one of its routes.
func newProcessingMux() (*http.ServeMux, *repository.OrderMemory) {
	catalog := service.NewCatalog(repository.NewSampleCatalog())
	orders := repository.NewOrderMemory()
	cartService := service.NewCart(repository.NewCartMemory(), orders, &catalog)
	h := NewCart(&cartService)
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, orders
}

func postProcessing(t *testing.T, mux *http.ServeMux, path, employeeID string, want int, wantBody string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if employeeID != "" {
		req.Header.Set("X-Dev-Employee-Id", employeeID)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("POST %s: got %d %q, want %d", path, rec.Code, rec.Body.String(), want)
	}
	if wantBody != "" && rec.Body.String() != wantBody {
		t.Fatalf("POST %s: body %q, want %q", path, rec.Body.String(), wantBody)
	}
	return rec
}

func storedOrder(t *testing.T, orders *repository.OrderMemory, id int64) domain.Order {
	t.Helper()
	order, err := orders.OrderByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return order
}
