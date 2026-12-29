package repository

import (
	"context"
	"errors"

	"gogrocery/internal/domain"
)

// ErrPaymentExists indicates a duplicate create attempt.
var ErrPaymentExists = errors.New("payment already exists for this order")

// ErrPaymentNotFound means no payment is stored for the order.
var ErrPaymentNotFound = errors.New("no payment for this order")

// PaymentRepository stores payments. Business rules stay in the payment service.
type PaymentRepository interface {
	// Stores a new payment, assigns its id, and returns the stored payment.
	Create(ctx context.Context, payment domain.Payment) (domain.Payment, error)

	// Replaces the stored payment for the same order.
	Save(ctx context.Context, payment domain.Payment) error

	// Returns the payment for this order.
	PaymentByOrderID(ctx context.Context, orderID int64) (domain.Payment, error)
}

// TransactionalPaymentRepository locks the order before apply and saves the
// resulting payment, its transactions and the updated order atomically.
type TransactionalPaymentRepository interface {
	PaymentRepository
	Pay(ctx context.Context, orderID int64, apply func(*domain.Order) (domain.Payment, error)) (domain.Payment, error)
}
