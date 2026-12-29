package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/repository/memory"
	"gogrocery/internal/repository/postgres"
	"gogrocery/internal/testutil"
)

type stores struct {
	catalog  repository.CatalogRepository
	carts    repository.CartRepository
	orders   repository.OrderRepository
	payments repository.PaymentRepository
}

func TestRepositories(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		testRepositories(t, stores{memory.NewSampleCatalog(), memory.NewCart(), memory.NewOrder(), memory.NewPayment()})
	})
	t.Run("postgres", func(t *testing.T) {
		pool := testutil.NewTestPool(t)
		testRepositories(t, stores{postgres.NewCatalog(pool), postgres.NewCart(pool), postgres.NewOrder(pool), postgres.NewPayment(pool)})
	})
}

func testRepositories(t *testing.T, s stores) {
	t.Run("catalog", func(t *testing.T) { testCatalog(t, s.catalog) })
	t.Run("cart", func(t *testing.T) { testCartItemChanges(t, s.carts) })
	t.Run("order", func(t *testing.T) { testOrderSave(t, s.orders) })
	t.Run("stale order", func(t *testing.T) { testOrderRejectsStaleSave(t, s.orders) })
	t.Run("payment", func(t *testing.T) { testPayment(t, s.orders, s.payments) })
	t.Run("cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, cartErr := s.carts.CartByID(ctx, 1)
		_, orderErr := s.orders.OrderByID(ctx, 1)
		_, paymentErr := s.payments.PaymentByOrderID(ctx, 1)
		for name, err := range map[string]error{"cart": cartErr, "order": orderErr, "payment": paymentErr, "write": s.carts.ClearCart(ctx, 1)} {
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s: got %v, want context.Canceled", name, err)
			}
		}
	})
}

func testCatalog(t *testing.T, c repository.CatalogRepository) {
	ctx := t.Context()
	stores, err := c.Stores(ctx)
	if err != nil || len(stores) != 3 || stores[2].Active {
		t.Fatalf("stores: %+v, %v", stores, err)
	}
	if _, ok, err := c.Store(ctx, 999); err != nil || ok {
		t.Fatalf("missing store: %v, %v", ok, err)
	}
	product, ok, err := c.Product(ctx, 2)
	if err != nil || !ok || product.Name != "Milk" {
		t.Fatalf("product: %+v, %v", product, err)
	}
	category, ok, err := c.Category(ctx, product.CategoryID)
	if err != nil || !ok || category.Name != "Dairy" {
		t.Fatalf("category: %+v, %v", category, err)
	}
	if ok, err := c.SetOfferQuantity(ctx, 1, 2, 7); err != nil || !ok {
		t.Fatalf("set stock: %v, %v", ok, err)
	}
	offers, err := c.OffersByStore(ctx, 1)
	if err != nil || len(offers) != 3 || offers[1].ProductID != 2 || offers[1].Quantity != 7 || offers[1].PriceCents != 399 {
		t.Fatalf("offers: %+v, %v", offers, err)
	}
	if ok, err := c.SetOfferQuantity(ctx, 1, 999, 1); err != nil || ok {
		t.Fatalf("missing offer: %v, %v", ok, err)
	}
}

func testPayment(t *testing.T, orders repository.OrderRepository, payments repository.PaymentRepository) {
	ctx := t.Context()
	order, err := orders.Create(ctx, domain.Order{CustomerID: 1, StoreID: 1, Status: domain.OrderConfirmed, TotalCents: 399})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payments.PaymentByOrderID(ctx, order.ID); !errors.Is(err, repository.ErrPaymentNotFound) {
		t.Fatalf("missing payment: %v", err)
	}
	payment := domain.Payment{OrderID: order.ID, Status: domain.PaymentSucceeded, AmountCents: 399}
	payment.Capture(399)
	payment, err = payments.Create(ctx, payment)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payments.Create(ctx, payment); !errors.Is(err, repository.ErrPaymentExists) {
		t.Fatalf("duplicate payment: %v", err)
	}
	if err := payment.Refund(100); err != nil {
		t.Fatal(err)
	}
	if err := payments.Save(ctx, payment); err != nil {
		t.Fatal(err)
	}
	wrong := payment
	wrong.OrderID = 999
	if err := payments.Save(ctx, wrong); !errors.Is(err, repository.ErrPaymentNotFound) {
		t.Fatalf("wrong order: %v", err)
	}
	got, err := payments.PaymentByOrderID(ctx, order.ID)
	if err != nil || got.ID != payment.ID || got.OrderID != order.ID || got.AmountCents != 399 || got.Status != domain.PaymentSucceeded || !slices.Equal(got.Transactions, payment.Transactions) {
		t.Fatalf("saved payment: %+v, %v", got, err)
	}
}
