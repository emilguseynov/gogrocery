package memory

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

func TestCartMemoryItemChanges(t *testing.T) {
	testCartItemChanges(t, NewCart())
}

func testCartItemChanges(t *testing.T, carts repository.CartRepository) {
	t.Helper()
	cart, err := carts.Create(domain.Cart{
		CustomerID: 1,
		StoreID:    1,
		Items:      []domain.CartItem{{ProductID: 1, Quantity: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := carts.Create(domain.Cart{
		CustomerID: 1,
		StoreID:    2,
		Items:      []domain.CartItem{{ProductID: 1, Quantity: 7}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// A caller holding an old cart must not be able to change stored quantities.
	cart.Items[0].Quantity = 99
	const adds = 20
	var wg sync.WaitGroup
	for range adds {
		wg.Go(func() {
			if err := carts.AddItem(cart.ID, 1, 1); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := carts.AddItem(cart.ID, 2, 1); err != nil {
		t.Fatal(err)
	}
	if err := carts.SetQuantity(cart.ID, 2, 4); err != nil {
		t.Fatal(err)
	}
	checkItems := func(id int64, want ...domain.CartItem) {
		t.Helper()
		got, err := carts.CartByID(id)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Items, want) {
			t.Fatalf("cart %d items: got %v, want %v", id, got.Items, want)
		}
	}
	first := domain.CartItem{ProductID: 1, Quantity: 2 + adds}
	checkItems(cart.ID, first, domain.CartItem{ProductID: 2, Quantity: 4})
	if err := carts.RemoveItem(cart.ID, 2); err != nil {
		t.Fatal(err)
	}
	checkItems(cart.ID, first)
	if err := carts.RemoveItem(cart.ID, 2); !errors.Is(err, repository.ErrCartItemNotFound) {
		t.Fatalf("remove missing item: got %v", err)
	}
	if err := carts.SetQuantity(cart.ID, 2, 5); !errors.Is(err, repository.ErrCartItemNotFound) {
		t.Fatalf("set missing item: got %v", err)
	}
	if err := carts.ClearCart(cart.ID); err != nil {
		t.Fatal(err)
	}
	active, err := carts.ActiveCartByCustomerAndStore(cart.CustomerID, cart.StoreID)
	if err != nil || active.ID != cart.ID || len(active.Items) != 0 {
		t.Fatalf("active cart after clear: got %+v, err %v", active, err)
	}
	checkItems(other.ID, domain.CartItem{ProductID: 1, Quantity: 7})
}
