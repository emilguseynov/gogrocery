package repository

import (
	"errors"

	"gogrocery/internal/domain"
)

// ErrPaymentNotFound means no payment is stored for the order.
var ErrPaymentNotFound = errors.New("no payment for this order")

// PaymentRepository stores payments. Business rules stay in the payment service.
type PaymentRepository interface {
	// Stores a new payment, assigns its id, and returns the stored payment.
	Create(payment domain.Payment) (domain.Payment, error)

	// Replaces the stored payment for the same order.
	Save(payment domain.Payment) error

	// Returns the payment for this order.
	PaymentByOrderID(orderID int64) (domain.Payment, error)
}
