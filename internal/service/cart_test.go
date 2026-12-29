package service

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository/memory"
)

func TestOpen(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	carts := memory.NewCart()
	svc := NewCart(carts, memory.NewOrder(), &catalog)

	first, err := svc.Open(context.Background(), domain.DevCustomerID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == 0 || first.CustomerID != domain.DevCustomerID || first.StoreID != 2 {
		t.Fatalf("first open: %+v", first)
	}
	if len(first.Items) != 0 {
		t.Fatalf("new cart items: %+v", first.Items)
	}

	second, err := svc.Open(context.Background(), domain.DevCustomerID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("second open id: got %d, want %d", second.ID, first.ID)
	}

	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, first.ID, 1, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Checkout(context.Background(), domain.DevCustomerID, first.ID); err != nil {
		t.Fatal(err)
	}

	again, err := svc.Open(context.Background(), domain.DevCustomerID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID {
		t.Fatalf("open after checkout id: got %d, want %d", again.ID, first.ID)
	}
	if len(again.Items) != 0 {
		t.Fatalf("cart after checkout: %+v", again.Items)
	}

	if _, err := svc.Open(context.Background(), domain.DevCustomerID, 3); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("inactive store: got %v", err)
	}
	if _, err := svc.Open(context.Background(), domain.DevCustomerID, 99); !errors.Is(err, ErrStoreNotFound) {
		t.Fatalf("missing store: got %v", err)
	}
}

func TestView(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	carts := memory.NewCart()
	svc := NewCart(carts, memory.NewOrder(), &catalog)

	cart, err := svc.Open(context.Background(), domain.DevCustomerID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, cart.ID, 1, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, cart.ID, 3, 1); err != nil {
		t.Fatal(err)
	}

	view, err := svc.View(context.Background(), domain.DevCustomerID, cart.ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.ID != cart.ID || view.StoreID != 1 || view.TotalCents != 757 {
		t.Fatalf("view: %+v", view)
	}
	if len(view.Items) != 2 {
		t.Fatalf("view items: %+v", view.Items)
	}

	var banana, eggs CartLine
	for _, item := range view.Items {
		switch item.ProductID {
		case 1:
			banana = item
		case 3:
			eggs = item
		}
	}
	if banana.Name != "Banana" || banana.Unit != domain.UnitKG || banana.Quantity != 2 || banana.PriceCents != 129 || !banana.Available {
		t.Fatalf("banana: %+v", banana)
	}
	if eggs.Name != "Eggs" || eggs.Unit != domain.UnitEach || eggs.Quantity != 1 || eggs.PriceCents != 499 || eggs.Available {
		t.Fatalf("eggs: %+v", eggs)
	}

	if _, err := svc.View(context.Background(), domain.DevCustomerID+1, cart.ID); err == nil {
		t.Fatal("other customer viewed the cart")
	} else {
		var notOwned CartNotOwnedError
		if !errors.As(err, &notOwned) {
			t.Fatalf("other customer: got %v", err)
		}
	}
}

func TestSetQuantity(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	carts := memory.NewCart()
	svc := NewCart(carts, memory.NewOrder(), &catalog)

	cart, err := svc.Open(context.Background(), domain.DevCustomerID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, cart.ID, 1, 2); err != nil {
		t.Fatal(err)
	}

	updated, err := svc.SetQuantity(t.Context(), domain.DevCustomerID, cart.ID, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Items) != 1 || updated.Items[0].Quantity != 4 {
		t.Fatalf("set quantity: %+v", updated.Items)
	}

	want := storedItems(t, &svc, cart.ID)
	if _, err := svc.SetQuantity(t.Context(), domain.DevCustomerID, cart.ID, 1, 0); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("zero quantity: got %v", err)
	}
	assertStoredItems(t, &svc, cart.ID, want)
	if _, err := svc.SetQuantity(t.Context(), domain.DevCustomerID, cart.ID, 1, -1); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("negative quantity: got %v", err)
	}
	assertStoredItems(t, &svc, cart.ID, want)
	if _, err := svc.SetQuantity(t.Context(), domain.DevCustomerID, cart.ID, 2, 1); err == nil {
		t.Fatal("missing item was updated")
	} else {
		var missing CartItemNotFoundError
		if !errors.As(err, &missing) || missing.ProductID != 2 {
			t.Fatalf("missing item: got %v", err)
		}
	}
	assertStoredItems(t, &svc, cart.ID, want)
	var notOwned CartNotOwnedError
	if _, err := svc.SetQuantity(t.Context(), domain.DevCustomerID+1, cart.ID, 1, 9); !errors.As(err, &notOwned) {
		t.Fatalf("other customer: got %v", err)
	}
	assertStoredItems(t, &svc, cart.ID, want)
}

func TestAddItem(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	carts := memory.NewCart()
	orders := memory.NewOrder()
	svc := NewCart(carts, orders, &catalog)

	created, err := carts.Create(t.Context(), domain.Cart{CustomerID: domain.DevCustomerID, StoreID: 2})
	if err != nil {
		t.Fatal(err)
	}

	cart, err := svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(cart.Items) != 1 || cart.Items[0].ProductID != 1 || cart.Items[0].Quantity != 2 {
		t.Fatalf("first add: %+v", cart.Items)
	}

	cart, err = svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(cart.Items) != 1 || cart.Items[0].Quantity != 5 {
		t.Fatalf("second add: %+v", cart.Items)
	}

	want := storedItems(t, &svc, created.ID)
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 3, 1); !errors.Is(err, ErrProductNotInStore) {
		t.Fatalf("product from another store: got %v", err)
	}
	assertStoredItems(t, &svc, created.ID, want)
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 1, 0); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("zero quantity: got %v", err)
	}
	assertStoredItems(t, &svc, created.ID, want)
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 1, -3); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("negative quantity: got %v", err)
	}
	assertStoredItems(t, &svc, created.ID, want)
	var notOwned CartNotOwnedError
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID+1, created.ID, 1, 1); !errors.As(err, &notOwned) {
		t.Fatalf("other customer: got %v", err)
	}
	assertStoredItems(t, &svc, created.ID, want)
}

// storedItems copies the stored lines so a later write to the stored slice shows up.
func storedItems(t *testing.T, svc *Cart, cartID int64) []domain.CartItem {
	t.Helper()
	cart, err := svc.Get(t.Context(), domain.DevCustomerID, cartID)
	if err != nil {
		t.Fatal(err)
	}
	return append([]domain.CartItem(nil), cart.Items...)
}

func assertStoredItems(t *testing.T, svc *Cart, cartID int64, want []domain.CartItem) {
	t.Helper()
	got := storedItems(t, svc, cartID)
	if len(got) != len(want) {
		t.Fatalf("stored items: got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("stored item %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestRemoveItem(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	carts := memory.NewCart()
	svc := NewCart(carts, memory.NewOrder(), &catalog)

	created, err := carts.Create(t.Context(), domain.Cart{CustomerID: domain.DevCustomerID, StoreID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 1, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 2, 1); err != nil {
		t.Fatal(err)
	}

	cart, err := svc.RemoveItem(t.Context(), domain.DevCustomerID, created.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(cart.Items) != 1 || cart.Items[0].ProductID != 2 {
		t.Fatalf("after remove: %+v", cart.Items)
	}

	stored, err := svc.Get(t.Context(), domain.DevCustomerID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Items) != 1 || stored.Items[0].ProductID != 2 {
		t.Fatalf("stored cart: %+v", stored.Items)
	}

	_, err = svc.RemoveItem(t.Context(), domain.DevCustomerID, created.ID, 1)
	var missing CartItemNotFoundError
	if !errors.As(err, &missing) || missing.ProductID != 1 {
		t.Fatalf("missing item: got %v", err)
	}
}

func TestCheckout(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	carts := memory.NewCart()
	orders := memory.NewOrder()
	svc := NewCart(carts, orders, &catalog)

	created, err := carts.Create(t.Context(), domain.Cart{CustomerID: domain.DevCustomerID, StoreID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Checkout(context.Background(), domain.DevCustomerID, created.ID); !errors.Is(err, ErrEmptyCart) {
		t.Fatalf("empty cart: got %v", err)
	}

	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, created.ID, 1, 2); err != nil {
		t.Fatal(err)
	}

	order, err := svc.Checkout(context.Background(), domain.DevCustomerID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != domain.OrderPlaced || order.TotalCents != 298 {
		t.Fatalf("order: %+v", order)
	}
	// Checkout records the initial PLACED change. The actor is the customer id.
	actor := strconv.FormatInt(domain.DevCustomerID, 10)
	if len(order.StatusChanges) != 1 || order.StatusChanges[0].From != "" || order.StatusChanges[0].To != domain.OrderPlaced || order.StatusChanges[0].Actor != actor {
		t.Fatalf("status changes: %+v", order.StatusChanges)
	}
	if len(order.Items) != 1 || order.Items[0].Name != "Banana" || order.Items[0].Unit != domain.UnitKG || order.Items[0].PriceCents != 149 || order.Items[0].Quantity != 2 {
		t.Fatalf("order item: %+v", order.Items)
	}

	stored, err := orders.OrderByID(t.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.TotalCents != 298 || stored.Items[0].PriceCents != 149 {
		t.Fatalf("stored order: %+v", stored)
	}
	if len(stored.StatusChanges) != 1 || stored.StatusChanges[0].To != domain.OrderPlaced || stored.StatusChanges[0].Actor != actor {
		t.Fatalf("stored status changes: %+v", stored.StatusChanges)
	}

	cart, err := svc.Get(t.Context(), domain.DevCustomerID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cart.Items) != 0 {
		t.Fatalf("cart after checkout: %+v", cart.Items)
	}
	if _, err := svc.Checkout(context.Background(), domain.DevCustomerID, created.ID); !errors.Is(err, ErrEmptyCart) {
		t.Fatalf("second checkout: got %v", err)
	}
}

type cancelAfterCreate struct {
	*memory.Order
	cancel context.CancelFunc
}

func (r cancelAfterCreate) Create(ctx context.Context, order domain.Order) (domain.Order, error) {
	saved, err := r.Order.Create(ctx, order)
	r.cancel()
	return saved, err
}

func TestCheckoutCancellationAfterOrderCreation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	catalog := NewCatalog(memory.NewSampleCatalog())
	carts := memory.NewCart()
	svc := NewCart(carts, cancelAfterCreate{memory.NewOrder(), cancel}, &catalog)
	cart, err := carts.Create(ctx, domain.Cart{CustomerID: 1, StoreID: 1, Items: []domain.CartItem{{ProductID: 1, Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Checkout(ctx, 1, cart.ID); err != nil {
		t.Fatal(err)
	}
	got, err := carts.CartByID(t.Context(), cart.ID)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("cart after committed checkout: %+v, %v", got, err)
	}
}
