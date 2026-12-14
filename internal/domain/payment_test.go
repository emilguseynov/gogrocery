package domain

import (
	"errors"
	"testing"
)

// Capture and refund are payment records. A refund that would take the
// refunded total above the captured total is rejected and adds no record.
// Payment statuses are not order statuses.

func TestPaymentCaptureAndRefund(t *testing.T) {
	paid := Payment{OrderID: 7, AmountCents: 1000, Status: PaymentSucceeded}
	paid.Capture(1000)
	if err := paid.Refund(400); err != nil {
		t.Fatal(err)
	}
	if err := paid.Refund(600); err != nil {
		t.Fatalf("refund the rest of the capture: %v", err)
	}
	if err := paid.Refund(1); !errors.Is(err, ErrRefundExceedsCaptured) {
		t.Fatalf("one cent over the capture: got %v", err)
	}

	want := []PaymentTransaction{
		{Type: PaymentCapture, AmountCents: 1000},
		{Type: PaymentRefund, AmountCents: 400},
		{Type: PaymentRefund, AmountCents: 600},
	}
	if len(paid.Transactions) != len(want) {
		t.Fatalf("transactions: got %+v", paid.Transactions)
	}
	for i := range want {
		if paid.Transactions[i] != want[i] {
			t.Fatalf("transaction %d: got %+v, want %+v", i, paid.Transactions[i], want[i])
		}
	}

	over := Payment{OrderID: 8, AmountCents: 500, Status: PaymentSucceeded}
	over.Capture(500)
	if err := over.Refund(501); !errors.Is(err, ErrRefundExceedsCaptured) || len(over.Transactions) != 1 {
		t.Fatalf("refund above a single capture: %+v err %v", over.Transactions, err)
	}
	if over.Transactions[0].Type != PaymentCapture || over.Transactions[0].AmountCents != 500 {
		t.Fatalf("capture was changed: %+v", over.Transactions[0])
	}

	// A failed payment has no capture, so the order total is not refundable.
	failed := Payment{OrderID: 9, AmountCents: 1000, Status: PaymentFailed}
	if err := failed.Refund(1000); !errors.Is(err, ErrRefundExceedsCaptured) || len(failed.Transactions) != 0 {
		t.Fatalf("refund of a failed payment: %+v err %v", failed.Transactions, err)
	}
}

func TestPaymentStatusSeparateFromOrder(t *testing.T) {
	if PaymentSucceeded == "" || PaymentFailed == "" || PaymentSucceeded == PaymentFailed {
		t.Fatalf("statuses: success %q failure %q", PaymentSucceeded, PaymentFailed)
	}
	orders := []OrderStatus{
		OrderConfirmed,
		OrderAwaitingPayment,
		OrderReadyForDelivery,
		OrderPaymentFailed,
		OrderCancelled,
	}
	for _, status := range orders {
		if string(PaymentSucceeded) == string(status) || string(PaymentFailed) == string(status) {
			t.Fatalf("payment status collides with order status %s", status)
		}
	}
	if string(PaymentCapture) != "CAPTURE" || string(PaymentRefund) != "REFUND" {
		t.Fatalf("transaction types: capture %q refund %q", PaymentCapture, PaymentRefund)
	}
}
