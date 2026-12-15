package domain

import "errors"

// PaymentStatus is the outcome of a simulated payment.
// It is not an order status.
type PaymentStatus string

const (
	PaymentSucceeded PaymentStatus = "SUCCEEDED"
	PaymentFailed    PaymentStatus = "FAILED"
)

// PaymentTransactionType is a capture or a refund recorded against a payment.
type PaymentTransactionType string

const (
	PaymentCapture PaymentTransactionType = "CAPTURE"
	PaymentRefund  PaymentTransactionType = "REFUND"
)

// ErrRefundNotPositive means the refund amount is zero or negative.
var ErrRefundNotPositive = errors.New("refund amount must be positive")

// ErrRefundExceedsCaptured means the refund would take the refunded total
// above the captured total.
var ErrRefundExceedsCaptured = errors.New("refund exceeds captured amount")

// PaymentTransaction is one capture or refund, in cents.
type PaymentTransaction struct {
	Type        PaymentTransactionType
	AmountCents int64
}

// Payment is the simulated payment for one order.
// Status stays a payment fact and is kept apart from the order status.
type Payment struct {
	ID           int64
	OrderID      int64
	AmountCents  int64
	Status       PaymentStatus
	Transactions []PaymentTransaction
}

// Capture records a capture of amountCents.
func (p *Payment) Capture(amountCents int64) {
	p.Transactions = append(p.Transactions, PaymentTransaction{
		Type:        PaymentCapture,
		AmountCents: amountCents,
	})
}

// Refund records a refund when amountCents is positive and the refunded
// total would still not pass the captured total. A rejected refund leaves
// transactions unchanged.
func (p *Payment) Refund(amountCents int64) error {
	if amountCents <= 0 {
		return ErrRefundNotPositive
	}
	captured, refunded := p.capturedAndRefunded()
	if amountCents > captured-refunded {
		return ErrRefundExceedsCaptured
	}
	p.Transactions = append(p.Transactions, PaymentTransaction{
		Type:        PaymentRefund,
		AmountCents: amountCents,
	})
	return nil
}

func (p *Payment) capturedAndRefunded() (captured, refunded int64) {
	for _, tx := range p.Transactions {
		switch tx.Type {
		case PaymentCapture:
			captured += tx.AmountCents
		case PaymentRefund:
			refunded += tx.AmountCents
		}
	}
	return captured, refunded
}
