package handler

import (
	"context"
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

	postProcessing(t, mux, "/orders/"+itoa(own.ID)+"/processing", "", http.StatusBadRequest, codeInvalidRequest)
	postProcessing(t, mux, "/orders/"+itoa(own.ID)+"/processing", strconv.FormatInt(domain.DevEmployeeID+1, 10), http.StatusBadRequest, codeInvalidRequest)
	if got := storedOrder(t, orders, own.ID); got.Status != domain.OrderPlaced || len(got.StatusChanges) != 1 {
		t.Fatalf("rejected employee changed the order: %+v", got)
	}

	postProcessing(t, mux, "/orders/abc/processing", employeeID, http.StatusBadRequest, codeInvalidRequest)
	postProcessing(t, mux, "/orders/99/processing", employeeID, http.StatusNotFound, codeNotFound)
	postProcessing(t, mux, "/orders/"+itoa(foreign.ID)+"/processing", employeeID, http.StatusNotFound, codeNotFound)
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
	postProcessing(t, mux, "/orders/"+itoa(own.ID)+"/processing", employeeID, http.StatusConflict, codeInvalidStatusChange)
	if got := storedOrder(t, orders, own.ID); got.Status != domain.OrderStoreProcessing || len(got.StatusChanges) != 2 {
		t.Fatalf("second start changed the order: %+v", got)
	}

	postProcessing(t, mux, "/orders/"+itoa(completed.ID)+"/processing", employeeID, http.StatusConflict, codeInvalidStatusChange)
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

// postProcessing checks the JSON error code when wantCode is set.
func postProcessing(t *testing.T, mux *http.ServeMux, path, employeeID string, want int, wantCode string) *httptest.ResponseRecorder {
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
	if wantCode != "" {
		assertErrorBody(t, rec, want, wantCode)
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

func TestFulfillHTTP(t *testing.T) {
	mux, orders, catalog := newFulfillMux()
	employeeID := strconv.FormatInt(domain.DevEmployeeID, 10)

	const storeID int64 = 1
	const milkID int64 = 2
	const requested int64 = 5
	const inStock int64 = 3

	milk := mustOffer(t, catalog, storeID, milkID)
	if milk.Quantity <= inStock {
		t.Fatalf("milk offer: %+v", milk)
	}
	setupQty := milk.Quantity - inStock
	setup := placeHTTPLine(t, mux, storeID, milkID, setupQty)
	setupPrice := setup.Items[0].PriceCents
	postProcessing(t, mux, "/orders/"+itoa(setup.ID)+"/processing", employeeID, http.StatusOK, "")
	rec := postProcessing(t, mux, "/orders/"+itoa(setup.ID)+"/fulfillment", employeeID, http.StatusOK, "")
	var setupBody fulfilledOrderResponse
	decodeBody(t, rec, &setupBody)
	if setupBody.Status != domain.OrderConfirmed || setupBody.TotalCents != setupQty*setupPrice || len(setupBody.Items) != 1 {
		t.Fatalf("setup fulfill: %+v", setupBody)
	}
	if setupBody.Items[0].FulfilledQuantity != setupQty || setupBody.Items[0].Quantity != setupQty {
		t.Fatalf("setup line: %+v", setupBody.Items[0])
	}
	if got := mustOffer(t, catalog, storeID, milkID); got.Quantity != inStock {
		t.Fatalf("stock left: got %+v, want %d", got, inStock)
	}

	placed := placeHTTPLine(t, mux, storeID, milkID, requested)
	if len(placed.Items) != 1 || placed.Items[0].ProductID != milkID || placed.Items[0].Quantity != requested || placed.Items[0].PriceCents <= 0 {
		t.Fatalf("placed: %+v", placed)
	}
	price := placed.Items[0].PriceCents
	name := placed.Items[0].Name
	postProcessing(t, mux, "/orders/"+itoa(placed.ID)+"/processing", employeeID, http.StatusOK, "")
	rec = postProcessing(t, mux, "/orders/"+itoa(placed.ID)+"/fulfillment", employeeID, http.StatusOK, "")
	var body fulfilledOrderResponse
	decodeBody(t, rec, &body)
	if body.ID != placed.ID || body.StoreID != storeID || body.Status != domain.OrderConfirmed || body.TotalCents != inStock*price {
		t.Fatalf("response: %+v", body)
	}
	if len(body.Items) != 1 {
		t.Fatalf("response items: %+v", body.Items)
	}
	item := body.Items[0]
	if item.ProductID != milkID || item.Name != name || item.Quantity != requested || item.PriceCents != price || item.FulfilledQuantity != inStock {
		t.Fatalf("response line: %+v", item)
	}
	if len(body.StatusChanges) != 3 {
		t.Fatalf("response history: %+v", body.StatusChanges)
	}
	last := body.StatusChanges[2]
	if last.From != domain.OrderStoreProcessing || last.To != domain.OrderConfirmed || last.Actor != employeeID {
		t.Fatalf("response last change: %+v", last)
	}
	if got := mustOffer(t, catalog, storeID, milkID); got.Quantity != 0 {
		t.Fatalf("milk stock: got %+v", got)
	}
	stored := storedOrder(t, orders, placed.ID)
	if stored.Status != domain.OrderConfirmed || stored.TotalCents != inStock*price || len(stored.StatusChanges) != 3 || len(stored.Items) != 1 {
		t.Fatalf("stored: %+v", stored)
	}
	if stored.Items[0].ProductID != milkID || stored.Items[0].Quantity != requested || stored.Items[0].PriceCents != price || stored.StatusChanges[2].Actor != employeeID {
		t.Fatalf("stored line: %+v", stored)
	}

	// A repeated request must leave the fulfilled order and the empty stock alone.
	again := postEmployee(t, mux, "/orders/"+itoa(placed.ID)+"/fulfillment", employeeID)
	if again.Code != http.StatusOK && again.Code != http.StatusConflict {
		t.Fatalf("repeat: got %d %q", again.Code, again.Body.String())
	}
	if again.Code == http.StatusOK {
		var repeated fulfilledOrderResponse
		decodeBody(t, again, &repeated)
		if repeated.Status != domain.OrderConfirmed || repeated.TotalCents != inStock*price || len(repeated.Items) != 1 {
			t.Fatalf("repeat response: %+v", repeated)
		}
		line := repeated.Items[0]
		if line.ProductID != milkID || line.Quantity != requested || line.FulfilledQuantity != inStock || line.PriceCents != price {
			t.Fatalf("repeat line: %+v", line)
		}
	}
	if got := mustOffer(t, catalog, storeID, milkID); got.Quantity != 0 {
		t.Fatalf("repeat stock: got %+v", got)
	}
	stored = storedOrder(t, orders, placed.ID)
	if stored.Status != domain.OrderConfirmed || stored.TotalCents != inStock*price || len(stored.StatusChanges) != 3 || stored.Items[0].Quantity != requested {
		t.Fatalf("repeat stored: %+v", stored)
	}

	miss := postEmployee(t, mux, "/orders/"+itoa(placed.ID)+"/fulfillment", "")
	assertErrorBody(t, miss, http.StatusBadRequest, codeInvalidRequest)
	if got := mustOffer(t, catalog, storeID, milkID); got.Quantity != 0 {
		t.Fatalf("stock after missing employee: got %+v", got)
	}
}

type fulfilledOrderResponse struct {
	ID            int64                   `json:"id"`
	StoreID       int64                   `json:"storeId"`
	Status        domain.OrderStatus      `json:"status"`
	TotalCents    int64                   `json:"totalCents"`
	Items         []fulfilledItemResponse `json:"items"`
	StatusChanges []statusChangeBody      `json:"statusChanges"`
}

type fulfilledItemResponse struct {
	ProductID         int64  `json:"productId"`
	Name              string `json:"name"`
	Quantity          int64  `json:"quantity"`
	FulfilledQuantity int64  `json:"fulfilledQuantity"`
	PriceCents        int64  `json:"priceCents"`
}

func placeHTTPLine(t *testing.T, mux *http.ServeMux, storeID, productID, quantity int64) orderResponse {
	t.Helper()
	opened := doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":`+itoa(storeID)+`}`, http.StatusOK)
	var cart cartResponse
	decodeBody(t, opened, &cart)
	doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/items", `{"productId":`+itoa(productID)+`,"quantity":`+itoa(quantity)+`}`, http.StatusOK)
	checked := doJSON(t, mux, http.MethodPost, "/carts/"+itoa(cart.ID)+"/checkout", "", http.StatusCreated)
	var order orderResponse
	decodeBody(t, checked, &order)
	if order.Status != domain.OrderPlaced || order.StoreID != storeID {
		t.Fatalf("placed: %+v", order)
	}
	return order
}

func newFulfillMux() (*http.ServeMux, *repository.OrderMemory, *service.Catalog) {
	catalog := service.NewCatalog(repository.NewSampleCatalog())
	orders := repository.NewOrderMemory()
	cartService := service.NewCart(repository.NewCartMemory(), orders, &catalog)
	h := NewCart(&cartService)
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, orders, &catalog
}

func mustOffer(t *testing.T, catalog *service.Catalog, storeID, productID int64) domain.StoreOffer {
	t.Helper()
	offer, ok, err := catalog.Offer(context.Background(), storeID, productID)
	if err != nil {
		t.Fatalf("offer store %d product %d: %v", storeID, productID, err)
	}
	if !ok {
		t.Fatalf("offer store %d product %d: missing", storeID, productID)
	}
	return offer
}

func postEmployee(t *testing.T, mux *http.ServeMux, path, employeeID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, nil)
	if employeeID != "" {
		req.Header.Set(devEmployeeHeader, employeeID)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}
