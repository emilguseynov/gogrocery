package repository_test

import (
	"errors"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

func testOrderRejectsStaleSave(t *testing.T, orders repository.OrderRepository) {
	order, err := orders.Create(t.Context(), domain.Order{
		CustomerID: 1, StoreID: 1, TotalCents: 258, Status: domain.OrderPlaced,
		Items: []domain.OrderItem{{ProductID: 1, Name: "Banana", Unit: domain.UnitKG, Quantity: 2, PriceCents: 129}},
	})
	if err != nil {
		t.Fatal(err)
	}
	stale, err := orders.OrderByID(t.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := order.ChangeStatus(domain.OrderCancelled, "1"); err != nil {
		t.Fatal(err)
	}
	if err := orders.Save(t.Context(), order, domain.OrderPlaced); err != nil {
		t.Fatal(err)
	}
	if err := stale.ChangeStatus(domain.OrderStoreProcessing, "2"); err != nil {
		t.Fatal(err)
	}
	stale.Items[0].FulfilledQuantity = 1
	if err := orders.Save(t.Context(), stale, domain.OrderPlaced); !errors.Is(err, repository.ErrOrderConflict) {
		t.Fatalf("stale save: got %v, want repository.ErrOrderConflict", err)
	}
	got, err := orders.OrderByID(t.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.OrderCancelled || len(got.StatusChanges) != 1 ||
		got.StatusChanges[0].To != domain.OrderCancelled || got.Items[0].FulfilledQuantity != 0 {
		t.Fatalf("stale save changed the stored order: %+v", got)
	}
}

func testOrderSave(t *testing.T, orders repository.OrderRepository) {

	first, err := orders.Create(t.Context(), domain.Order{
		CustomerID: domain.DevCustomerID,
		StoreID:    1,
		Status:     domain.OrderPlaced,
		Items: []domain.OrderItem{{
			ProductID:  1,
			Name:       "Banana",
			Unit:       domain.UnitKG,
			Quantity:   2,
			PriceCents: 129,
		}},
		TotalCents: 258,
		StatusChanges: []domain.OrderStatusChange{{
			From:  "",
			To:    domain.OrderPlaced,
			Actor: "1",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	second, err := orders.Create(t.Context(), domain.Order{
		CustomerID: domain.DevCustomerID,
		StoreID:    2,
		Status:     domain.OrderPlaced,
		TotalCents: 298,
	})
	if err != nil {
		t.Fatal(err)
	}

	first.Status = domain.OrderStoreProcessing
	first.StatusChanges = append(first.StatusChanges, domain.OrderStatusChange{
		From:  domain.OrderPlaced,
		To:    domain.OrderStoreProcessing,
		Actor: "2",
	})
	if err := orders.Save(t.Context(), first, domain.OrderPlaced); err != nil {
		t.Fatal(err)
	}

	loaded, err := orders.OrderByID(t.Context(), first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != domain.OrderStoreProcessing || loaded.TotalCents != 258 || loaded.StoreID != 1 {
		t.Fatalf("saved order: %+v", loaded)
	}
	if len(loaded.Items) != 1 || loaded.Items[0].Name != "Banana" || loaded.Items[0].Quantity != 2 || loaded.Items[0].PriceCents != 129 {
		t.Fatalf("saved items: %+v", loaded.Items)
	}
	if len(loaded.StatusChanges) != 2 || loaded.StatusChanges[0].To != domain.OrderPlaced || loaded.StatusChanges[0].Actor != "1" {
		t.Fatalf("saved history: %+v", loaded.StatusChanges)
	}
	last := loaded.StatusChanges[1]
	if last.From != domain.OrderPlaced || last.To != domain.OrderStoreProcessing || last.Actor != "2" {
		t.Fatalf("saved last change: %+v", last)
	}

	untouched, err := orders.OrderByID(t.Context(), second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if untouched.Status != domain.OrderPlaced || untouched.TotalCents != 298 || len(untouched.StatusChanges) != 0 {
		t.Fatalf("other order: %+v", untouched)
	}

	missing := first
	missing.ID = 50
	if err := orders.Save(t.Context(), missing, domain.OrderPlaced); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("missing order: got %v", err)
	}
	if _, err := orders.OrderByID(t.Context(), 50); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("save inserted an order: %v", err)
	}
}
