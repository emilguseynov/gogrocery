package service

import (
	"context"
	"errors"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository/memory"
)

func TestCatalogBrowse(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())

	stores, err := catalog.ActiveStores(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 2 {
		t.Fatalf("active stores: got %d, want 2", len(stores))
	}
	for _, store := range stores {
		if store.ID == 3 {
			t.Fatal("inactive store was listed")
		}
	}

	if _, err := catalog.Store(context.Background(), 3); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("inactive store: got %v, want ErrStoreNotFound", err)
	}
	store, err := catalog.Store(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if store.Name != "Downtown Market" {
		t.Fatalf("store name: got %q", store.Name)
	}

	products, err := catalog.StoreProducts(context.Background(), 1, "")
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

	found, err := catalog.StoreProducts(context.Background(), 1, "ban")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "Banana" {
		t.Fatalf("name search: %+v", found)
	}

	if _, err := catalog.StoreProducts(context.Background(), 3, ""); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("inactive store products: got %v, want ErrStoreNotFound", err)
	}
}

func mustOffer(t *testing.T, catalog *Catalog, storeID, productID int64) domain.StoreOffer {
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
