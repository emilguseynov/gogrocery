package httphandler

import (
	"net/http"
	"testing"

	"gogrocery/internal/repository/memory"
	"gogrocery/internal/service"

	"github.com/gin-gonic/gin"
)

func TestListStoreProducts(t *testing.T) {
	mux := newCatalogMux()

	all := doJSON(t, mux, http.MethodGet, "/stores/1/products", "", http.StatusOK)
	var products []storeProductResponse
	decodeBody(t, all, &products)
	if len(products) != 3 {
		t.Fatalf("all products: got %d, want 3", len(products))
	}
	names := make(map[string]bool, len(products))
	for _, product := range products {
		names[product.Name] = true
	}
	for _, want := range []string{"Banana", "Milk", "Eggs"} {
		if !names[want] {
			t.Fatalf("all products missing %s: %+v", want, products)
		}
	}

	found := doJSON(t, mux, http.MethodGet, "/stores/1/products?name=ban", "", http.StatusOK)
	decodeBody(t, found, &products)
	if len(products) != 1 || products[0].Name != "Banana" || products[0].PriceCents != 129 {
		t.Fatalf("name search: %+v", products)
	}
}

func newCatalogMux() http.Handler {
	catalog := service.NewCatalog(memory.NewSampleCatalog())
	h := NewCatalog(&catalog)
	mux := gin.New()
	h.Register(mux)
	return mux
}
