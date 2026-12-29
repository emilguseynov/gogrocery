package service

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/repository/memory"
)

// Pay selects success or failure for the fulfilled order total.
// Payment status stays a payment fact: success is not delivery, and
// failure is not cancellation.

func TestPaySuccessAndFailure(t *testing.T) {
	cart, payments, orders := newPayFixture(t)
	employee := domain.SampleDevEmployee()

	const storeID int64 = 1
	const milkID int64 = 2
	const requested int64 = 5
	const inStock int64 = 3

	milk := mustOffer(t, cart.catalog, storeID, milkID)
	if milk.Quantity <= inStock {
		t.Fatalf("milk offer: %+v", milk)
	}
	confirmOrder(t, cart, employee, domain.CartItem{ProductID: milkID, Quantity: milk.Quantity - inStock})
	if got := mustOffer(t, cart.catalog, storeID, milkID); got.Quantity != inStock {
		t.Fatalf("stock left: got %+v, want %d", got, inStock)
	}

	partial := confirmOrder(t, cart, employee, domain.CartItem{ProductID: milkID, Quantity: requested})
	price := orderItem(t, partial, milkID).PriceCents
	wantTotal := inStock * price
	if partial.TotalCents != wantTotal || partial.TotalCents == requested*price {
		t.Fatalf("fulfilled total: got %d, want %d", partial.TotalCents, wantTotal)
	}
	if _, err := payments.Get(t.Context(), domain.DevCustomerID, partial.ID); !errors.Is(err, repository.ErrPaymentNotFound) {
		t.Fatalf("payment before pay: %v", err)
	}

	placed := checkOutItems(t, cart, storeID, domain.CartItem{ProductID: 1, Quantity: 2})
	if _, err := payments.Pay(t.Context(), domain.DevCustomerID, placed.ID, true); !errors.Is(err, ErrOrderNotConfirmed) {
		t.Fatalf("pay placed order: %v", err)
	}
	if got, err := orders.OrderByID(t.Context(), placed.ID); err != nil || got.Status != domain.OrderPlaced || len(got.StatusChanges) != 1 {
		t.Fatalf("placed order changed: %+v err %v", got, err)
	}

	if _, err := payments.Pay(t.Context(), domain.DevCustomerID+1, partial.ID, true); !errors.Is(err, ErrOrderNotOwned) {
		t.Fatalf("other customer: %v", err)
	}
	if got, err := orders.OrderByID(t.Context(), partial.ID); err != nil || got.Status != domain.OrderConfirmed || len(got.StatusChanges) != 3 {
		t.Fatalf("other customer changed the order: %+v err %v", got, err)
	}
	if _, err := payments.Get(t.Context(), domain.DevCustomerID, partial.ID); !errors.Is(err, repository.ErrPaymentNotFound) {
		t.Fatalf("payment after rejected pay: %v", err)
	}

	paid, err := payments.Pay(t.Context(), domain.DevCustomerID, partial.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	assertPaid(t, paid, partial.ID, wantTotal, true)
	stored, err := orders.OrderByID(t.Context(), partial.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertPaymentOutcome(t, stored, domain.OrderReadyForDelivery)
	if stored.TotalCents != wantTotal {
		t.Fatalf("order total changed: got %d", stored.TotalCents)
	}
	if string(paid.Status) == string(stored.Status) {
		t.Fatalf("payment status %s matches the order status", paid.Status)
	}

	again, err := payments.Get(t.Context(), domain.DevCustomerID, partial.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertSamePayment(t, again, paid)
	if got, err := orders.OrderByID(t.Context(), partial.ID); err != nil || got.Status != stored.Status || len(got.StatusChanges) != len(stored.StatusChanges) {
		t.Fatalf("get changed the order: %+v", got)
	}

	if _, err := payments.Pay(t.Context(), domain.DevCustomerID, partial.ID, false); !errors.Is(err, ErrOrderNotConfirmed) {
		t.Fatalf("pay again: %v", err)
	}
	if got, err := orders.OrderByID(t.Context(), partial.ID); err != nil || got.Status != domain.OrderReadyForDelivery || len(got.StatusChanges) != 5 {
		t.Fatalf("second pay changed the order: %+v err %v", got, err)
	}
	if got, err := payments.Get(t.Context(), domain.DevCustomerID, partial.ID); err != nil || got.Status != domain.PaymentSucceeded || len(got.Transactions) != 1 {
		t.Fatalf("second pay changed the payment: %+v err %v", got, err)
	}

	// A different order can fail. Its total is that order's total, not the first order's.
	failedOrder := confirmOrder(t, cart, employee, domain.CartItem{ProductID: 1, Quantity: 2})
	if failedOrder.TotalCents == wantTotal || failedOrder.TotalCents <= 0 {
		t.Fatalf("second total: got %d, first %d", failedOrder.TotalCents, wantTotal)
	}
	failed, err := payments.Pay(t.Context(), domain.DevCustomerID, failedOrder.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	assertPaid(t, failed, failedOrder.ID, failedOrder.TotalCents, false)
	stored, err = orders.OrderByID(t.Context(), failedOrder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status == domain.OrderCancelled {
		t.Fatal("failed payment cancelled the order")
	}
	assertPaymentOutcome(t, stored, domain.OrderPaymentFailed)
	if string(failed.Status) == string(stored.Status) {
		t.Fatalf("payment status %s matches the order status", failed.Status)
	}

	seen, err := payments.Get(t.Context(), domain.DevCustomerID, failedOrder.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertSamePayment(t, seen, failed)
	if got, err := orders.OrderByID(t.Context(), failedOrder.ID); err != nil || got.Status != domain.OrderPaymentFailed || len(got.StatusChanges) != 5 {
		t.Fatalf("get changed the failed order: %+v", got)
	}
	if _, err := payments.Pay(t.Context(), domain.DevCustomerID, failedOrder.ID, true); !errors.Is(err, ErrOrderNotConfirmed) {
		t.Fatalf("pay a failed order: %v", err)
	}
	if got, err := orders.OrderByID(t.Context(), failedOrder.ID); err != nil || got.Status != domain.OrderPaymentFailed {
		t.Fatalf("retry changed the failed order: %+v err %v", got, err)
	}
}

func TestRefundAboveCaptured(t *testing.T) {
	cart, payments, orders := newPayFixture(t)
	employee := domain.SampleDevEmployee()

	order := confirmOrder(t, cart, employee, domain.CartItem{ProductID: 1, Quantity: 2})
	if order.TotalCents != 258 {
		t.Fatalf("order total: got %d, want 258", order.TotalCents)
	}
	paid, err := payments.Pay(t.Context(), domain.DevCustomerID, order.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	assertPaid(t, paid, order.ID, order.TotalCents, true)

	const partial int64 = 129
	refunded, err := payments.Refund(t.Context(), domain.DevCustomerID, order.ID, partial)
	if err != nil {
		t.Fatal(err)
	}
	if refunded.Status != domain.PaymentSucceeded || refunded.AmountCents != order.TotalCents {
		t.Fatalf("refund changed the payment: %+v", refunded)
	}
	assertTransactions(t, refunded.Transactions,
		domain.PaymentTransaction{Type: domain.PaymentCapture, AmountCents: order.TotalCents},
		domain.PaymentTransaction{Type: domain.PaymentRefund, AmountCents: partial},
	)
	stored, err := orders.OrderByID(t.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertPaymentOutcome(t, stored, domain.OrderReadyForDelivery)

	if _, err := payments.Refund(t.Context(), domain.DevCustomerID, order.ID, order.TotalCents); !errors.Is(err, domain.ErrRefundExceedsCaptured) {
		t.Fatalf("refund above what is still captured: %v", err)
	}
	seen, err := payments.Get(t.Context(), domain.DevCustomerID, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertSamePayment(t, seen, refunded)
	if got, err := orders.OrderByID(t.Context(), order.ID); err != nil || got.Status != domain.OrderReadyForDelivery || len(got.StatusChanges) != len(stored.StatusChanges) {
		t.Fatalf("rejected refund changed the order: %+v", got)
	}

	rest, err := payments.Refund(t.Context(), domain.DevCustomerID, order.ID, order.TotalCents-partial)
	if err != nil {
		t.Fatalf("refund the remaining capture: %v", err)
	}
	assertTransactions(t, rest.Transactions,
		domain.PaymentTransaction{Type: domain.PaymentCapture, AmountCents: order.TotalCents},
		domain.PaymentTransaction{Type: domain.PaymentRefund, AmountCents: partial},
		domain.PaymentTransaction{Type: domain.PaymentRefund, AmountCents: order.TotalCents - partial},
	)
	if _, err := payments.Refund(t.Context(), domain.DevCustomerID, order.ID, 1); !errors.Is(err, domain.ErrRefundExceedsCaptured) {
		t.Fatalf("refund after the capture is exhausted: %v", err)
	}
	seen, err = payments.Get(t.Context(), domain.DevCustomerID, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertSamePayment(t, seen, rest)

	failedOrder := confirmOrder(t, cart, employee, domain.CartItem{ProductID: 1, Quantity: 1})
	failed, err := payments.Pay(t.Context(), domain.DevCustomerID, failedOrder.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if failed.AmountCents != failedOrder.TotalCents || len(failed.Transactions) != 0 {
		t.Fatalf("failed payment: %+v", failed)
	}
	if _, err := payments.Refund(t.Context(), domain.DevCustomerID, failedOrder.ID, failed.AmountCents); !errors.Is(err, domain.ErrRefundExceedsCaptured) {
		t.Fatalf("refund a failed payment: %v", err)
	}
	if got, err := payments.Get(t.Context(), domain.DevCustomerID, failedOrder.ID); err != nil || len(got.Transactions) != 0 || got.Status != domain.PaymentFailed {
		t.Fatalf("failed payment after refund: %+v err %v", got, err)
	}
	if got, err := orders.OrderByID(t.Context(), failedOrder.ID); err != nil || got.Status != domain.OrderPaymentFailed || got.Status == domain.OrderCancelled {
		t.Fatalf("refund changed the failed order: %+v err %v", got, err)
	}
}

func TestRefundNotPositive(t *testing.T) {
	cart, payments, orders := newPayFixture(t)
	employee := domain.SampleDevEmployee()

	order := confirmOrder(t, cart, employee, domain.CartItem{ProductID: 1, Quantity: 2})
	paid, err := payments.Pay(t.Context(), domain.DevCustomerID, order.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := orders.OrderByID(t.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, amount := range []int64{0, -1, -order.TotalCents} {
		if got, err := payments.Refund(t.Context(), domain.DevCustomerID, order.ID, amount); err == nil {
			t.Fatalf("refund %d accepted: %+v", amount, got)
		}
		seen, err := payments.Get(t.Context(), domain.DevCustomerID, order.ID)
		if err != nil {
			t.Fatal(err)
		}
		assertSamePayment(t, seen, paid)
		if got, err := orders.OrderByID(t.Context(), order.ID); err != nil || got.Status != stored.Status || len(got.StatusChanges) != len(stored.StatusChanges) {
			t.Fatalf("refund %d changed the order: %+v err %v", amount, got, err)
		}
	}

	// A rejected negative refund must not raise what can still be refunded.
	if _, err := payments.Refund(t.Context(), domain.DevCustomerID, order.ID, order.TotalCents+1); !errors.Is(err, domain.ErrRefundExceedsCaptured) {
		t.Fatalf("refund above capture after negative refunds: %v", err)
	}
	full, err := payments.Refund(t.Context(), domain.DevCustomerID, order.ID, order.TotalCents)
	if err != nil {
		t.Fatal(err)
	}
	assertTransactions(t, full.Transactions,
		domain.PaymentTransaction{Type: domain.PaymentCapture, AmountCents: order.TotalCents},
		domain.PaymentTransaction{Type: domain.PaymentRefund, AmountCents: order.TotalCents},
	)
}

func newPayFixture(t *testing.T) (*Cart, *Payment, *memory.Order) {
	t.Helper()
	catalog := NewCatalog(memory.NewSampleCatalog())
	orders := memory.NewOrder()
	cart := NewCart(memory.NewCart(), orders, &catalog)
	payments := NewPayment(memory.NewPayment(), orders)
	return &cart, &payments, orders
}

func confirmOrder(t *testing.T, cart *Cart, employee domain.DevEmployee, items ...domain.CartItem) domain.Order {
	t.Helper()
	started := startProcessing(t, cart, employee, employee.StoreID, items...)
	done, err := cart.Fulfill(context.Background(), employee, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != domain.OrderConfirmed || done.TotalCents <= 0 {
		t.Fatalf("confirmed: %+v", done)
	}
	return done
}

func assertPaid(t *testing.T, payment domain.Payment, orderID, amount int64, succeed bool) {
	t.Helper()
	want := domain.PaymentFailed
	if succeed {
		want = domain.PaymentSucceeded
	}
	if payment.ID == 0 || payment.OrderID != orderID || payment.AmountCents != amount || payment.Status != want {
		t.Fatalf("payment: %+v, want order %d amount %d status %s", payment, orderID, amount, want)
	}
	if succeed {
		assertTransactions(t, payment.Transactions, domain.PaymentTransaction{Type: domain.PaymentCapture, AmountCents: amount})
		return
	}
	if len(payment.Transactions) != 0 {
		t.Fatalf("failed payment recorded transactions: %+v", payment.Transactions)
	}
}

func assertPaymentOutcome(t *testing.T, order domain.Order, to domain.OrderStatus) {
	t.Helper()
	customer := strconv.FormatInt(domain.DevCustomerID, 10)
	if order.Status != to {
		t.Fatalf("status: got %s, want %s", order.Status, to)
	}
	if order.Status == domain.OrderCancelled {
		t.Fatal("payment cancelled the order")
	}
	if len(order.StatusChanges) != 5 {
		t.Fatalf("history: %+v", order.StatusChanges)
	}
	awaiting := order.StatusChanges[3]
	last := order.StatusChanges[4]
	if awaiting.From != domain.OrderConfirmed || awaiting.To != domain.OrderAwaitingPayment || awaiting.Actor != customer {
		t.Fatalf("awaiting payment: %+v", awaiting)
	}
	if last.From != domain.OrderAwaitingPayment || last.To != to || last.Actor != customer {
		t.Fatalf("last change: %+v, want %s by %s", last, to, customer)
	}
}

func assertSamePayment(t *testing.T, got, want domain.Payment) {
	t.Helper()
	if got.ID != want.ID || got.OrderID != want.OrderID || got.AmountCents != want.AmountCents || got.Status != want.Status {
		t.Fatalf("payment: got %+v, want %+v", got, want)
	}
	assertTransactions(t, got.Transactions, want.Transactions...)
}

func assertTransactions(t *testing.T, got []domain.PaymentTransaction, want ...domain.PaymentTransaction) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("transactions: got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("transaction %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}
