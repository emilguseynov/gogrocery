package service

import (
	"errors"
	"strconv"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

func TestStartProcessing(t *testing.T) {
	catalog := NewCatalog(repository.NewSampleCatalog())
	orders := repository.NewOrderMemory()
	svc := NewCart(repository.NewCartMemory(), orders, &catalog)

	employee := domain.SampleDevEmployee()
	if employee.StoreID != 1 {
		t.Fatalf("sample employee store: got %d, want 1", employee.StoreID)
	}
	// Riverside Market. Store membership follows the employee value, not a fixed store.
	other := domain.DevEmployee{ID: employee.ID + 1, Name: "riverside", StoreID: 2}

	own := placeOrder(t, svc, employee.StoreID)
	foreign := placeOrder(t, svc, other.StoreID)

	if _, err := svc.StartProcessing(other, own.ID); !errors.Is(err, ErrOrderNotAtStore) {
		t.Fatalf("other employee, sample store: got %v", err)
	}
	if _, err := svc.StartProcessing(employee, foreign.ID); !errors.Is(err, ErrOrderNotAtStore) {
		t.Fatalf("sample employee, other store: got %v", err)
	}
	for _, id := range []int64{own.ID, foreign.ID} {
		stored, err := orders.OrderByID(id)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Status != domain.OrderPlaced || len(stored.StatusChanges) != 1 {
			t.Fatalf("rejected start changed order %d: %+v", id, stored)
		}
	}

	started, err := svc.StartProcessing(employee, own.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, started, employee)
	stored, err := orders.OrderByID(own.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, stored, employee)
	if stored.TotalCents != own.TotalCents || len(stored.Items) != 1 || stored.Items[0].PriceCents != own.Items[0].PriceCents {
		t.Fatalf("snapshot changed: %+v", stored)
	}

	if _, err := svc.StartProcessing(employee, own.ID); !errors.Is(err, domain.ErrStatusChangeNotAllowed) {
		t.Fatalf("start again: got %v", err)
	}
	stored, err = orders.OrderByID(own.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, stored, employee)

	started, err = svc.StartProcessing(other, foreign.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, started, other)

	completed, err := orders.Create(domain.Order{
		CustomerID: domain.DevCustomerID,
		StoreID:    employee.StoreID,
		Status:     domain.OrderDelivered,
		TotalCents: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartProcessing(employee, completed.ID); !errors.Is(err, domain.ErrStatusChangeNotAllowed) {
		t.Fatalf("delivered: got %v", err)
	}
	stored, err = orders.OrderByID(completed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != domain.OrderDelivered || len(stored.StatusChanges) != 0 {
		t.Fatalf("delivered was changed: %+v", stored)
	}

	if _, err := svc.StartProcessing(employee, 99); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("missing order: got %v", err)
	}
}

func placeOrder(t *testing.T, svc Cart, storeID int64) domain.Order {
	t.Helper()
	cart, err := svc.Open(domain.DevCustomerID, storeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddItem(domain.DevCustomerID, cart.ID, 1, 2); err != nil {
		t.Fatal(err)
	}
	order, err := svc.Checkout(domain.DevCustomerID, cart.ID)
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != domain.OrderPlaced || order.StoreID != storeID || len(order.StatusChanges) != 1 {
		t.Fatalf("placed: %+v", order)
	}
	return order
}

func assertStartedBy(t *testing.T, order domain.Order, employee domain.DevEmployee) {
	t.Helper()
	actor := strconv.FormatInt(employee.ID, 10)
	if order.Status != domain.OrderStoreProcessing || order.StoreID != employee.StoreID {
		t.Fatalf("started: %+v", order)
	}
	if len(order.StatusChanges) != 2 {
		t.Fatalf("history: %+v", order.StatusChanges)
	}
	if order.StatusChanges[0].To != domain.OrderPlaced || order.StatusChanges[0].Actor != strconv.FormatInt(domain.DevCustomerID, 10) {
		t.Fatalf("placed change: %+v", order.StatusChanges[0])
	}
	last := order.StatusChanges[1]
	if last.From != domain.OrderPlaced || last.To != domain.OrderStoreProcessing || last.Actor != actor {
		t.Fatalf("last change: %+v, want actor %s", last, actor)
	}
}
