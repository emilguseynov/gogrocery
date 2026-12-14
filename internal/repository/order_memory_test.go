package repository

import (
	"errors"
	"testing"

	"gogrocery/internal/domain"
)

func TestOrderMemorySave(t *testing.T) {
	var orders OrderRepository = NewOrderMemory()

	first, err := orders.Create(domain.Order{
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

	second, err := orders.Create(domain.Order{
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
	if err := orders.Save(first); err != nil {
		t.Fatal(err)
	}

	loaded, err := orders.OrderByID(first.ID)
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

	untouched, err := orders.OrderByID(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if untouched.Status != domain.OrderPlaced || untouched.TotalCents != 298 || len(untouched.StatusChanges) != 0 {
		t.Fatalf("other order: %+v", untouched)
	}

	missing := first
	missing.ID = 50
	if err := orders.Save(missing); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("missing order: got %v", err)
	}
	if _, err := orders.OrderByID(50); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("save inserted an order: %v", err)
	}
}
