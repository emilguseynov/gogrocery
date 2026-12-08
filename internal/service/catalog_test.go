package service

import (
	"errors"
	"testing"

	"gogrocery/internal/repository"
)

func TestCatalogBrowse(t *testing.T) {
	data := repository.NewSampleCatalog()
	catalog := &Catalog{data: &data}

	stores := catalog.ActiveStores()
	if len(stores) != 2 {
		t.Fatalf("active stores: got %d, want 2", len(stores))
	}
	for _, store := range stores {
		if store.ID == 3 {
			t.Fatal("inactive store was listed")
		}
	}

	if _, err := catalog.Store(3); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("inactive store: got %v, want ErrStoreNotFound", err)
	}
	store, err := catalog.Store(1)
	if err != nil {
		t.Fatal(err)
	}
	if store.Name != "Downtown Market" {
		t.Fatalf("store name: got %q", store.Name)
	}

	products, err := catalog.StoreProducts(1, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 3 {
		t.Fatalf("store products: got %d, want 3", len(products))
	}
	var eggsAvailable bool
	for _, product := range products {
		if product.ID == 3 {
			eggsAvailable = product.Available
			if product.PriceCents != 499 || product.Category != "Dairy" {
				t.Fatalf("eggs: %+v", product)
			}
		}
	}
	if eggsAvailable {
		t.Fatal("eggs with zero stock were available")
	}

	found, err := catalog.StoreProducts(1, "ban")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "Banana" {
		t.Fatalf("name search: %+v", found)
	}

	if _, err := catalog.StoreProducts(3, ""); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("inactive store products: got %v, want ErrStoreNotFound", err)
	}
}
