package httphandler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/repository/memory"
	"gogrocery/internal/service"

	"github.com/gin-gonic/gin"
)

// Every handler error is JSON: {"code":"...","message":"..."}.
// 400 is invalid input, 404 a missing record, 409 a conflict, and 500 hides the cause.

const (
	codeInvalidRequest        = "invalid_request"
	codeNotFound              = "not_found"
	codeCartEmpty             = "cart_empty"
	codeInvalidStatusChange   = "invalid_status_change"
	codeNothingToFulfill      = "nothing_to_fulfill"
	codeRefundExceedsCaptured = "refund_exceeds_captured"
	codeInternal              = "internal"
)

var shortCode = regexp.MustCompile(`^[a-z][a-z_]*$`)

type errorCase struct {
	name   string
	method string
	path   string
	header string
	value  string
	body   string
	status int
	code   string
}

func TestHTTPErrorsAreJSON(t *testing.T) {
	mux := newAPIMux(memory.NewOrder())
	customerID := strconv.FormatInt(domain.DevCustomerID, 10)
	employeeID := strconv.FormatInt(domain.DevEmployeeID, 10)
	operatorID := strconv.FormatInt(domain.DevOperatorID, 10)

	opened := doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":2}`, http.StatusOK)
	var cart cartResponse
	decodeBody(t, opened, &cart)
	cartPath := "/carts/" + itoa(cart.ID)

	placed := placeHTTPOrder(t, mux, domain.SampleDevEmployee().StoreID)
	placedPath := "/orders/" + itoa(placed.ID)
	paid := fulfillHTTP(t, mux, employeeID)
	postPayment(t, mux, paid.ID, `{"succeed":true}`, http.StatusCreated, "")
	paidPath := "/orders/" + itoa(paid.ID)

	eggsOpened := doJSON(t, mux, http.MethodPost, "/carts", `{"storeId":1}`, http.StatusOK)
	var eggsCart cartResponse
	decodeBody(t, eggsOpened, &eggsCart)
	doJSON(t, mux, http.MethodPost, "/carts/"+itoa(eggsCart.ID)+"/items", `{"productId":3,"quantity":2}`, http.StatusOK)
	eggsChecked := doJSON(t, mux, http.MethodPost, "/carts/"+itoa(eggsCart.ID)+"/checkout", "", http.StatusCreated)
	var eggsOrder orderResponse
	decodeBody(t, eggsChecked, &eggsOrder)
	postProcessing(t, mux, "/orders/"+itoa(eggsOrder.ID)+"/processing", employeeID, http.StatusOK, "")
	eggsPath := "/orders/" + itoa(eggsOrder.ID) + "/fulfillment"

	cases := []errorCase{
		// Catalog
		{"store bad id", http.MethodGet, "/stores/abc", "", "", "", http.StatusBadRequest, codeInvalidRequest},
		{"store missing", http.MethodGet, "/stores/99", "", "", "", http.StatusNotFound, codeNotFound},
		{"products bad id", http.MethodGet, "/stores/abc/products", "", "", "", http.StatusBadRequest, codeInvalidRequest},
		{"products missing store", http.MethodGet, "/stores/99/products", "", "", "", http.StatusNotFound, codeNotFound},

		// Cart
		{"open without customer", http.MethodPost, "/carts", "", "", `{"storeId":1}`, http.StatusBadRequest, codeInvalidRequest},
		{"open malformed body", http.MethodPost, "/carts", devCustomerHeader, customerID, `{`, http.StatusBadRequest, codeInvalidRequest},
		{"open zero store", http.MethodPost, "/carts", devCustomerHeader, customerID, `{"storeId":0}`, http.StatusBadRequest, codeInvalidRequest},
		{"open inactive store", http.MethodPost, "/carts", devCustomerHeader, customerID, `{"storeId":3}`, http.StatusNotFound, codeNotFound},
		{"cart bad id", http.MethodGet, "/carts/abc", devCustomerHeader, customerID, "", http.StatusBadRequest, codeInvalidRequest},
		{"cart missing", http.MethodGet, "/carts/99", devCustomerHeader, customerID, "", http.StatusNotFound, codeNotFound},
		{"add malformed body", http.MethodPost, cartPath + "/items", devCustomerHeader, customerID, `{`, http.StatusBadRequest, codeInvalidRequest},
		{"add zero quantity", http.MethodPost, cartPath + "/items", devCustomerHeader, customerID, `{"productId":1,"quantity":0}`, http.StatusBadRequest, codeInvalidRequest},
		{"add negative quantity", http.MethodPost, cartPath + "/items", devCustomerHeader, customerID, `{"productId":1,"quantity":-1}`, http.StatusBadRequest, codeInvalidRequest},
		{"add other store product", http.MethodPost, cartPath + "/items", devCustomerHeader, customerID, `{"productId":3,"quantity":1}`, http.StatusBadRequest, codeInvalidRequest},
		{"add to missing cart", http.MethodPost, "/carts/99/items", devCustomerHeader, customerID, `{"productId":1,"quantity":1}`, http.StatusNotFound, codeNotFound},
		{"set quantity missing line", http.MethodPut, cartPath + "/items/2", devCustomerHeader, customerID, `{"quantity":1}`, http.StatusNotFound, codeNotFound},
		{"remove missing line", http.MethodDelete, cartPath + "/items/2", devCustomerHeader, customerID, "", http.StatusNotFound, codeNotFound},
		{"checkout empty cart", http.MethodPost, cartPath + "/checkout", devCustomerHeader, customerID, "", http.StatusConflict, codeCartEmpty},

		// Store employee
		{"processing without employee", http.MethodPost, placedPath + "/processing", "", "", "", http.StatusBadRequest, codeInvalidRequest},
		{"processing bad id", http.MethodPost, "/orders/abc/processing", devEmployeeHeader, employeeID, "", http.StatusBadRequest, codeInvalidRequest},
		{"processing missing order", http.MethodPost, "/orders/99/processing", devEmployeeHeader, employeeID, "", http.StatusNotFound, codeNotFound},
		{"processing paid order", http.MethodPost, paidPath + "/processing", devEmployeeHeader, employeeID, "", http.StatusConflict, codeInvalidStatusChange},
		{"fulfill missing order", http.MethodPost, "/orders/99/fulfillment", devEmployeeHeader, employeeID, "", http.StatusNotFound, codeNotFound},
		{"fulfill nothing in stock", http.MethodPost, eggsPath, devEmployeeHeader, employeeID, "", http.StatusConflict, codeNothingToFulfill},

		// Payment
		{"pay without customer", http.MethodPost, paidPath + "/payment", "", "", `{"succeed":true}`, http.StatusBadRequest, codeInvalidRequest},
		{"pay missing choice", http.MethodPost, placedPath + "/payment", devCustomerHeader, customerID, `{}`, http.StatusBadRequest, codeInvalidRequest},
		{"pay missing order", http.MethodPost, "/orders/99/payment", devCustomerHeader, customerID, `{"succeed":true}`, http.StatusNotFound, codeNotFound},
		{"pay unconfirmed order", http.MethodPost, placedPath + "/payment", devCustomerHeader, customerID, `{"succeed":true}`, http.StatusConflict, codeInvalidStatusChange},
		{"payment not made", http.MethodGet, placedPath + "/payment", devCustomerHeader, customerID, "", http.StatusNotFound, codeNotFound},
		{"refund malformed body", http.MethodPost, paidPath + "/payment/refunds", devCustomerHeader, customerID, `{`, http.StatusBadRequest, codeInvalidRequest},
		{"refund above captured", http.MethodPost, paidPath + "/payment/refunds", devCustomerHeader, customerID, `{"amountCents":100000}`, http.StatusConflict, codeRefundExceedsCaptured},

		// Delivery
		{"delivery without operator", http.MethodPost, paidPath + "/delivery", "", "", `{"status":"OUT_FOR_DELIVERY"}`, http.StatusBadRequest, codeInvalidRequest},
		{"delivery malformed body", http.MethodPost, paidPath + "/delivery", devOperatorHeader, operatorID, `{`, http.StatusBadRequest, codeInvalidRequest},
		{"delivery unknown status", http.MethodPost, paidPath + "/delivery", devOperatorHeader, operatorID, `{"status":"FLYING"}`, http.StatusBadRequest, codeInvalidRequest},
		{"delivery missing order", http.MethodPost, "/orders/99/delivery", devOperatorHeader, operatorID, `{"status":"OUT_FOR_DELIVERY"}`, http.StatusNotFound, codeNotFound},
		{"delivery unpaid order", http.MethodPost, placedPath + "/delivery", devOperatorHeader, operatorID, `{"status":"OUT_FOR_DELIVERY"}`, http.StatusConflict, codeInvalidStatusChange},
		{"delivery skips out for delivery", http.MethodPost, paidPath + "/delivery", devOperatorHeader, operatorID, `{"status":"DELIVERED"}`, http.StatusConflict, codeInvalidStatusChange},
		{"delivery read without identity", http.MethodGet, paidPath + "/delivery", "", "", "", http.StatusBadRequest, codeInvalidRequest},
		{"delivery read missing order", http.MethodGet, "/orders/99/delivery", devOperatorHeader, operatorID, "", http.StatusNotFound, codeNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := sendWithHeader(mux, tc.method, tc.path, tc.header, tc.value, tc.body)
			assertErrorBody(t, rec, tc.status, tc.code)
		})
	}
}

func TestHTTPInternalErrorHidesCause(t *testing.T) {
	const cause = "pgx: dial tcp 10.0.0.5:5432: connection refused"
	mux := newAPIMux(failingOrders{err: errors.New(cause)})
	operatorID := strconv.FormatInt(domain.DevOperatorID, 10)

	for _, path := range []string{"/orders/1/delivery", "/orders/1/payment"} {
		header, value := devOperatorHeader, operatorID
		if strings.HasSuffix(path, "/payment") {
			header, value = devCustomerHeader, strconv.FormatInt(domain.DevCustomerID, 10)
		}
		rec := sendWithHeader(mux, http.MethodGet, path, header, value, "")
		body := assertErrorBody(t, rec, http.StatusInternalServerError, codeInternal)
		for _, leak := range []string{"pgx", "10.0.0.5", "connection refused"} {
			if strings.Contains(rec.Body.String(), leak) || strings.Contains(body.Message, leak) {
				t.Fatalf("GET %s leaks %q: %q", path, leak, rec.Body.String())
			}
		}
	}
}

type errorBody struct {
	Code    string
	Message string
}

// assertErrorBody checks the status, the JSON content type, and a body with
// exactly a short code and a non-empty message.
func assertErrorBody(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) errorBody {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status: got %d %q, want %d", rec.Code, rec.Body.String(), status)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type: got %q, want application/json; body %q", ct, rec.Body.String())
	}
	var fields map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		t.Fatalf("body is not JSON: %q: %v", rec.Body.String(), err)
	}
	if len(fields) != 2 {
		t.Fatalf("body must have only code and message: %q", rec.Body.String())
	}
	gotCode, ok := fields["code"].(string)
	if !ok || !shortCode.MatchString(gotCode) {
		t.Fatalf("code: %q", rec.Body.String())
	}
	message, ok := fields["message"].(string)
	if !ok || strings.TrimSpace(message) == "" {
		t.Fatalf("message: %q", rec.Body.String())
	}
	if gotCode != code {
		t.Fatalf("code: got %q, want %q; body %q", gotCode, code, rec.Body.String())
	}
	return errorBody{Code: gotCode, Message: message}
}

// sendWithHeader sends at most the one identity header it is given.
func sendWithHeader(mux http.Handler, method, path, header, value, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if header != "" {
		req.Header.Set(header, value)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func newAPIMux(orders repository.OrderRepository) http.Handler {
	catalog := service.NewCatalog(memory.NewSampleCatalog())
	cartService := service.NewCart(memory.NewCart(), orders, &catalog)
	payService := service.NewPayment(memory.NewPayment(), orders)
	deliveryService := service.NewDelivery(orders)
	catalogHandler := NewCatalog(&catalog)
	mux := gin.New()
	catalogHandler.Register(mux)
	NewCart(&cartService).Register(mux)
	NewPayment(&payService).Register(mux)
	NewDelivery(&deliveryService).Register(mux)
	return mux
}

// failingOrders fails every call with an error that must not reach the client.
type failingOrders struct {
	err error
}

func (f failingOrders) Create(context.Context, domain.Order) (domain.Order, error) {
	return domain.Order{}, f.err
}
func (f failingOrders) Save(context.Context, domain.Order, domain.OrderStatus) error { return f.err }
func (f failingOrders) OrderByID(context.Context, int64) (domain.Order, error) {
	return domain.Order{}, f.err
}

func TestCatalogRepositoryErrorIsInternal(t *testing.T) {
	const cause = "pgx: dial tcp 10.0.0.5:5432: connection refused"
	catalog := service.NewCatalog(failingCatalog{err: errors.New(cause)})
	cartService := service.NewCart(memory.NewCart(), memory.NewOrder(), &catalog)
	mux := gin.New()
	catalogHandler := NewCatalog(&catalog)
	cartHandler := NewCart(&cartService)
	catalogHandler.Register(mux)
	cartHandler.Register(mux)

	customerID := strconv.FormatInt(domain.DevCustomerID, 10)
	cases := []errorCase{
		{"list stores", http.MethodGet, "/stores", "", "", "", http.StatusInternalServerError, codeInternal},
		{"get store", http.MethodGet, "/stores/1", "", "", "", http.StatusInternalServerError, codeInternal},
		{"list products", http.MethodGet, "/stores/1/products", "", "", "", http.StatusInternalServerError, codeInternal},
		{"open cart", http.MethodPost, "/carts", devCustomerHeader, customerID, `{"storeId":1}`, http.StatusInternalServerError, codeInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := sendWithHeader(mux, tc.method, tc.path, tc.header, tc.value, tc.body)
			body := assertErrorBody(t, rec, tc.status, tc.code)
			for _, leak := range []string{"pgx", "10.0.0.5", "connection refused"} {
				if strings.Contains(rec.Body.String(), leak) || strings.Contains(body.Message, leak) {
					t.Fatalf("%s %s leaks %q: %q", tc.method, tc.path, leak, rec.Body.String())
				}
			}
		})
	}
}

// failingCatalog fails every catalog call with an error that must not reach the client.
type failingCatalog struct {
	err error
}

func (f failingCatalog) Stores(context.Context) ([]domain.Store, error) {
	return nil, f.err
}
func (f failingCatalog) Store(context.Context, int64) (domain.Store, bool, error) {
	return domain.Store{}, false, f.err
}
func (f failingCatalog) Product(context.Context, int64) (domain.Product, bool, error) {
	return domain.Product{}, false, f.err
}
func (f failingCatalog) Category(context.Context, int64) (domain.Category, bool, error) {
	return domain.Category{}, false, f.err
}
func (f failingCatalog) OffersByStore(context.Context, int64) ([]domain.StoreOffer, error) {
	return nil, f.err
}
func (f failingCatalog) SetOfferQuantity(context.Context, int64, int64, int64) (bool, error) {
	return false, f.err
}
