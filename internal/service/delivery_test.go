package service

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/repository/memory"
)

// The operator moves a fulfilled and paid order to OUT_FOR_DELIVERY, then to
// DELIVERED. Each move names its target, is recorded with the operator as the
// actor, and a delivered order stays delivered.

func TestDeliveryAfterFulfillmentAndPayment(t *testing.T) {
	cart, payments, delivery, orders := newDeliveryFixture(t)
	employee := domain.SampleDevEmployee()
	operator := domain.SampleDevOperator()
	line := domain.CartItem{ProductID: 1, Quantity: 2}

	placed := checkOutItems(t, cart, employee.StoreID, line)
	assertDeliveryRejected(t, delivery, orders, placed.ID, domain.OrderOutForDelivery, domain.OrderPlaced, 1)

	processing := startProcessing(t, cart, employee, employee.StoreID, line)
	assertDeliveryRejected(t, delivery, orders, processing.ID, domain.OrderOutForDelivery, domain.OrderStoreProcessing, 2)

	confirmed := confirmOrder(t, cart, employee, line)
	assertDeliveryRejected(t, delivery, orders, confirmed.ID, domain.OrderOutForDelivery, domain.OrderConfirmed, 3)
	assertDeliveryRejected(t, delivery, orders, confirmed.ID, domain.OrderDelivered, domain.OrderConfirmed, 3)

	// An order waiting for payment is not paid. Delivery must not finish payment for it.
	awaiting := confirmOrder(t, cart, employee, line)
	setStatus(t, orders, awaiting.ID, domain.OrderAwaitingPayment)
	assertDeliveryRejected(t, delivery, orders, awaiting.ID, domain.OrderOutForDelivery, domain.OrderAwaitingPayment, 4)

	failed := confirmOrder(t, cart, employee, line)
	if _, err := payments.Pay(t.Context(), domain.DevCustomerID, failed.ID, false); err != nil {
		t.Fatal(err)
	}
	assertDeliveryRejected(t, delivery, orders, failed.ID, domain.OrderOutForDelivery, domain.OrderPaymentFailed, 5)

	cancelled := paidOrder(t, cart, payments, employee, line)
	setStatus(t, orders, cancelled.ID, domain.OrderCancelled)
	assertDeliveryRejected(t, delivery, orders, cancelled.ID, domain.OrderOutForDelivery, domain.OrderCancelled, 6)

	paid := paidOrder(t, cart, payments, employee, line)
	assertDeliveryRejected(t, delivery, orders, paid.ID, domain.OrderDelivered, domain.OrderReadyForDelivery, 5)
	for _, target := range []domain.OrderStatus{"", "FLYING", domain.OrderReadyForDelivery, domain.OrderAwaitingPayment, domain.OrderCancelled, domain.OrderConfirmed} {
		if _, err := delivery.Update(t.Context(), operator, paid.ID, target); !errors.Is(err, ErrNotDeliveryStatus) {
			t.Fatalf("update to %q: got %v, want %v", target, err, ErrNotDeliveryStatus)
		}
		assertStored(t, orders, paid.ID, domain.OrderReadyForDelivery, 5)
	}

	out, err := delivery.Update(t.Context(), operator, paid.ID, domain.OrderOutForDelivery)
	if err != nil {
		t.Fatal(err)
	}
	assertDeliveryChange(t, out, domain.OrderReadyForDelivery, domain.OrderOutForDelivery, 6)
	assertDeliveryChange(t, assertStored(t, orders, paid.ID, domain.OrderOutForDelivery, 6), domain.OrderReadyForDelivery, domain.OrderOutForDelivery, 6)
	if out.TotalCents != paid.TotalCents || len(out.Items) != len(paid.Items) {
		t.Fatalf("delivery changed the order contents: %+v", out)
	}
	assertDeliveryRejected(t, delivery, orders, paid.ID, domain.OrderOutForDelivery, domain.OrderOutForDelivery, 6)

	seen, err := delivery.Get(t.Context(), paid.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertDeliveryChange(t, seen, domain.OrderReadyForDelivery, domain.OrderOutForDelivery, 6)
	assertStored(t, orders, paid.ID, domain.OrderOutForDelivery, 6)

	delivered, err := delivery.Update(t.Context(), operator, paid.ID, domain.OrderDelivered)
	if err != nil {
		t.Fatal(err)
	}
	assertDeliveryChange(t, delivered, domain.OrderOutForDelivery, domain.OrderDelivered, 7)
	assertDeliveryChange(t, assertStored(t, orders, paid.ID, domain.OrderDelivered, 7), domain.OrderOutForDelivery, domain.OrderDelivered, 7)

	assertDeliveryRejected(t, delivery, orders, paid.ID, domain.OrderDelivered, domain.OrderDelivered, 7)
	assertDeliveryRejected(t, delivery, orders, paid.ID, domain.OrderOutForDelivery, domain.OrderDelivered, 7)
	if _, err := delivery.Update(t.Context(), operator, paid.ID, domain.OrderReadyForDelivery); err == nil {
		t.Fatal("delivered order moved back to READY_FOR_DELIVERY")
	}
	assertStored(t, orders, paid.ID, domain.OrderDelivered, 7)

	seen, err = delivery.Get(t.Context(), paid.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertDeliveryChange(t, seen, domain.OrderOutForDelivery, domain.OrderDelivered, 7)

	if _, err := delivery.Update(t.Context(), operator, 999, domain.OrderOutForDelivery); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("update missing order: %v", err)
	}
	if _, err := delivery.Get(t.Context(), 999); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("get missing order: %v", err)
	}
}

func TestDeliveryConcurrentUpdate(t *testing.T) {
	employee := domain.SampleDevEmployee()
	operator := domain.SampleDevOperator()
	const rounds = 8

	for round := 0; round < rounds; round++ {
		cart, payments, _, orders := newDeliveryFixture(t)
		reads := &readBarrier{Order: orders}
		delivery := NewDelivery(reads)
		paid := paidOrder(t, cart, payments, employee, domain.CartItem{ProductID: 1, Quantity: 2})

		for _, step := range []struct {
			from, to domain.OrderStatus
			changes  int
		}{
			{domain.OrderReadyForDelivery, domain.OrderOutForDelivery, 6},
			{domain.OrderOutForDelivery, domain.OrderDelivered, 7},
		} {
			errs := make([]error, 2)
			reads.arm(len(errs))
			start := make(chan struct{})
			var wg sync.WaitGroup
			wg.Add(len(errs))
			for i := range errs {
				go func() {
					defer wg.Done()
					<-start
					_, errs[i] = delivery.Update(t.Context(), operator, paid.ID, step.to)
				}()
			}
			close(start)
			wg.Wait()
			reads.disarm()

			succeeded := 0
			for _, err := range errs {
				switch {
				case err == nil:
					succeeded++
				case !errors.Is(err, domain.ErrStatusChangeNotAllowed):
					t.Fatalf("round %d %s: %v", round, step.to, err)
				}
			}
			if succeeded != 1 {
				t.Fatalf("round %d %s: %d requests succeeded, want 1", round, step.to, succeeded)
			}
			stored := assertStored(t, orders, paid.ID, step.to, step.changes)
			assertDeliveryChange(t, stored, step.from, step.to, step.changes)
		}
	}
}

// readBarrier returns each order read only after the armed number of readers
// have read, or a short wait passes. Unlocked updates then both hold the old
// status; a lock lets the first read return after the wait and the second
// read see its save.
type readBarrier struct {
	*memory.Order
	mu      sync.Mutex
	want    int
	arrived int
	release chan struct{}
}

func (r *readBarrier) arm(readers int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.want, r.arrived, r.release = readers, 0, make(chan struct{})
}

func (r *readBarrier) disarm() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.release = nil
}

func (r *readBarrier) OrderByID(ctx context.Context, id int64) (domain.Order, error) {
	order, err := r.Order.OrderByID(ctx, id)
	r.mu.Lock()
	release := r.release
	if release != nil {
		r.arrived++
		if r.arrived == r.want {
			close(release)
			r.release = nil
		}
	}
	r.mu.Unlock()
	if release != nil {
		select {
		case <-release:
		case <-time.After(20 * time.Millisecond):
		}
	}
	return order, err
}

func newDeliveryFixture(t *testing.T) (*Cart, *Payment, *Delivery, *memory.Order) {
	t.Helper()
	cart, payments, orders := newPayFixture(t)
	delivery := NewDelivery(orders)
	return cart, payments, &delivery, orders
}

func paidOrder(t *testing.T, cart *Cart, payments *Payment, employee domain.DevEmployee, items ...domain.CartItem) domain.Order {
	t.Helper()
	order := confirmOrder(t, cart, employee, items...)
	if _, err := payments.Pay(t.Context(), domain.DevCustomerID, order.ID, true); err != nil {
		t.Fatal(err)
	}
	paid, err := cart.orders.OrderByID(t.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paid.Status != domain.OrderReadyForDelivery || len(paid.StatusChanges) != 5 {
		t.Fatalf("paid: %+v", paid)
	}
	return paid
}

// setStatus stores a state the HTTP flow cannot leave an order in.
func setStatus(t *testing.T, orders *memory.Order, orderID int64, status domain.OrderStatus) {
	t.Helper()
	order, err := orders.OrderByID(t.Context(), orderID)
	if err != nil {
		t.Fatal(err)
	}
	expectedStatus := order.Status
	if err := order.ChangeStatus(status, strconv.FormatInt(domain.DevCustomerID, 10)); err != nil {
		t.Fatalf("set %s: %v", status, err)
	}
	if err := orders.Save(t.Context(), order, expectedStatus); err != nil {
		t.Fatal(err)
	}
}

func assertDeliveryRejected(t *testing.T, delivery *Delivery, orders *memory.Order, orderID int64, target, status domain.OrderStatus, changes int) {
	t.Helper()
	if _, err := delivery.Update(t.Context(), domain.SampleDevOperator(), orderID, target); !errors.Is(err, domain.ErrStatusChangeNotAllowed) {
		t.Fatalf("order %d %s to %s: got %v, want %v", orderID, status, target, err, domain.ErrStatusChangeNotAllowed)
	}
	assertStored(t, orders, orderID, status, changes)
}

func assertStored(t *testing.T, orders *memory.Order, orderID int64, status domain.OrderStatus, changes int) domain.Order {
	t.Helper()
	order, err := orders.OrderByID(t.Context(), orderID)
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != status || len(order.StatusChanges) != changes {
		t.Fatalf("order %d: got %s with %d changes, want %s with %d: %+v", orderID, order.Status, len(order.StatusChanges), status, changes, order.StatusChanges)
	}
	return order
}

func assertDeliveryChange(t *testing.T, order domain.Order, from, to domain.OrderStatus, changes int) {
	t.Helper()
	operator := strconv.FormatInt(domain.DevOperatorID, 10)
	if order.Status != to || len(order.StatusChanges) != changes {
		t.Fatalf("order %d: got %s with %d changes, want %s with %d", order.ID, order.Status, len(order.StatusChanges), to, changes)
	}
	last := order.StatusChanges[changes-1]
	if last.From != from || last.To != to || last.Actor != operator {
		t.Fatalf("last change: %+v, want %s to %s by %s", last, from, to, operator)
	}
	if changes == 7 {
		out := order.StatusChanges[5]
		if out.From != domain.OrderReadyForDelivery || out.To != domain.OrderOutForDelivery || out.Actor != operator {
			t.Fatalf("out for delivery change: %+v", out)
		}
	}
}
