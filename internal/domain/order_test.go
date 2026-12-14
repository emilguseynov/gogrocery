package domain

import (
	"errors"
	"testing"
)

// Legal moves are the forward path, cancel before the order leaves the
// store, and PAYMENT_FAILED from AWAITING_PAYMENT. DELIVERED, CANCELLED,
// and PAYMENT_FAILED are terminal.

func TestOrderStatusNames(t *testing.T) {
	names := map[OrderStatus]string{
		OrderPlaced:           "PLACED",
		OrderStoreProcessing:  "STORE_PROCESSING",
		OrderConfirmed:        "CONFIRMED",
		OrderAwaitingPayment:  "AWAITING_PAYMENT",
		OrderReadyForDelivery: "READY_FOR_DELIVERY",
		OrderOutForDelivery:   "OUT_FOR_DELIVERY",
		OrderDelivered:        "DELIVERED",
		OrderCancelled:        "CANCELLED",
		OrderPaymentFailed:    "PAYMENT_FAILED",
	}
	if len(names) != 9 {
		t.Fatalf("statuses: got %d", len(names))
	}
	for status, name := range names {
		if string(status) != name {
			t.Fatalf("status %q, want %q", status, name)
		}
	}
}

func TestChangeStatus(t *testing.T) {
	var order Order
	if err := order.ChangeStatus(OrderStoreProcessing, "1"); !errors.Is(err, ErrStatusChangeNotAllowed) {
		t.Fatalf("start at %s: got %v", OrderStoreProcessing, err)
	}
	if order.Status != "" || len(order.StatusChanges) != 0 {
		t.Fatalf("rejected start changed the order: %+v", order)
	}

	if err := order.ChangeStatus(OrderPlaced, "1"); err != nil {
		t.Fatal(err)
	}
	if order.Status != OrderPlaced {
		t.Fatalf("status: got %s", order.Status)
	}
	assertLastChange(t, order, "", OrderPlaced, "1")

	path := []struct {
		next  OrderStatus
		actor string
	}{
		{OrderStoreProcessing, "employee"},
		{OrderConfirmed, "employee"},
		{OrderAwaitingPayment, ""},
		{OrderReadyForDelivery, "employee"},
		{OrderOutForDelivery, "operator"},
		{OrderDelivered, "operator"},
	}
	for i, step := range path {
		if err := order.ChangeStatus(step.next, step.actor); err != nil {
			t.Fatalf("to %s: %v", step.next, err)
		}
		if order.Status != step.next {
			t.Fatalf("status: got %s, want %s", order.Status, step.next)
		}
		from := OrderPlaced
		if i > 0 {
			from = path[i-1].next
		}
		assertLastChange(t, order, from, step.next, step.actor)
		if len(order.StatusChanges) != i+2 {
			t.Fatalf("history length: got %d, want %d", len(order.StatusChanges), i+2)
		}
	}

	before := len(order.StatusChanges)
	if err := order.ChangeStatus(OrderReadyForDelivery, "operator"); !errors.Is(err, ErrStatusChangeNotAllowed) {
		t.Fatalf("delivered to ready: got %v", err)
	}
	if order.Status != OrderDelivered || len(order.StatusChanges) != before {
		t.Fatalf("rejected move changed the order: status %s changes %d", order.Status, len(order.StatusChanges))
	}
	assertLastChange(t, order, OrderOutForDelivery, OrderDelivered, "operator")
}

func TestCancelAndPaymentFailed(t *testing.T) {
	cancellable := []OrderStatus{
		OrderPlaced,
		OrderStoreProcessing,
		OrderConfirmed,
		OrderAwaitingPayment,
		OrderReadyForDelivery,
	}
	for _, from := range cancellable {
		order := orderThrough(t, from)
		if err := order.ChangeStatus(OrderCancelled, "1"); err != nil {
			t.Fatalf("cancel from %s: %v", from, err)
		}
		if order.Status != OrderCancelled {
			t.Fatalf("cancel from %s: status %s", from, order.Status)
		}
		assertLastChange(t, order, from, OrderCancelled, "1")
		if err := order.ChangeStatus(OrderPlaced, "1"); !errors.Is(err, ErrStatusChangeNotAllowed) || order.Status != OrderCancelled {
			t.Fatalf("leave cancelled: status %s err %v", order.Status, err)
		}
	}

	failed := orderThrough(t, OrderAwaitingPayment)
	if err := failed.ChangeStatus(OrderPaymentFailed, ""); err != nil {
		t.Fatal(err)
	}
	if failed.Status != OrderPaymentFailed {
		t.Fatalf("status: got %s", failed.Status)
	}
	assertLastChange(t, failed, OrderAwaitingPayment, OrderPaymentFailed, "")
	if err := failed.ChangeStatus(OrderReadyForDelivery, "employee"); !errors.Is(err, ErrStatusChangeNotAllowed) || failed.Status != OrderPaymentFailed {
		t.Fatalf("leave payment failed: status %s err %v", failed.Status, err)
	}
	if err := failed.ChangeStatus(OrderCancelled, "1"); !errors.Is(err, ErrStatusChangeNotAllowed) || failed.Status != OrderPaymentFailed {
		t.Fatalf("cancel payment failed: status %s err %v", failed.Status, err)
	}
}

func TestChangeStatusRejectsOtherMoves(t *testing.T) {
	illegal := []struct {
		from OrderStatus
		to   OrderStatus
	}{
		{OrderPlaced, OrderConfirmed},
		{OrderPlaced, OrderDelivered},
		{OrderPlaced, OrderPaymentFailed},
		{OrderPlaced, OrderReadyForDelivery},
		{OrderPlaced, OrderPlaced},
		{OrderStoreProcessing, OrderPlaced},
		{OrderConfirmed, OrderStoreProcessing},
		{OrderConfirmed, OrderPaymentFailed},
		{OrderAwaitingPayment, OrderConfirmed},
		{OrderReadyForDelivery, OrderAwaitingPayment},
		{OrderReadyForDelivery, OrderPaymentFailed},
		{OrderOutForDelivery, OrderReadyForDelivery},
		{OrderOutForDelivery, OrderCancelled},
		{OrderDelivered, OrderReadyForDelivery},
		{OrderDelivered, OrderOutForDelivery},
		{OrderDelivered, OrderCancelled},
		{OrderDelivered, OrderDelivered},
	}
	for _, move := range illegal {
		order := orderThrough(t, move.from)
		before := len(order.StatusChanges)
		err := order.ChangeStatus(move.to, "someone")
		if !errors.Is(err, ErrStatusChangeNotAllowed) {
			t.Fatalf("%s -> %s: got %v", move.from, move.to, err)
		}
		if order.Status != move.from || len(order.StatusChanges) != before {
			t.Fatalf("%s -> %s changed the order to %s (%d changes)", move.from, move.to, order.Status, len(order.StatusChanges))
		}
	}

	cancelled := orderThrough(t, OrderPlaced)
	if err := cancelled.ChangeStatus(OrderCancelled, "1"); err != nil {
		t.Fatal(err)
	}
	if err := cancelled.ChangeStatus(OrderPaymentFailed, "1"); !errors.Is(err, ErrStatusChangeNotAllowed) || cancelled.Status != OrderCancelled {
		t.Fatalf("cancelled to payment failed: status %s err %v", cancelled.Status, err)
	}
}

func orderThrough(t *testing.T, status OrderStatus) Order {
	t.Helper()
	var order Order
	steps := []OrderStatus{
		OrderPlaced,
		OrderStoreProcessing,
		OrderConfirmed,
		OrderAwaitingPayment,
		OrderReadyForDelivery,
		OrderOutForDelivery,
		OrderDelivered,
	}
	for _, step := range steps {
		if err := order.ChangeStatus(step, "walker"); err != nil {
			t.Fatalf("walk to %s: %v", step, err)
		}
		if step == status {
			return order
		}
	}
	t.Fatalf("not on the forward path: %s", status)
	return Order{}
}

func assertLastChange(t *testing.T, order Order, from, to OrderStatus, actor string) {
	t.Helper()
	if len(order.StatusChanges) == 0 {
		t.Fatal("no status changes")
	}
	got := order.StatusChanges[len(order.StatusChanges)-1]
	if got.From != from || got.To != to || got.Actor != actor {
		t.Fatalf("last change: got %+v, want from %s to %s by %q", got, from, to, actor)
	}
}
