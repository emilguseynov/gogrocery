package repository

import (
	"context"
	"errors"

	"gogrocery/internal/domain"
)

// ErrOrderNotFound means no order is stored for the given id.
var ErrOrderNotFound = errors.New("no order for this id")

// ErrOrderConflict means the stored status changed since the order was read.
var ErrOrderConflict = errors.New("order status changed concurrently")

// OrderRepository stores orders. Business rules stay in the cart service.
type OrderRepository interface {
	// Stores a new order, assigns its id, and returns the stored order.
	Create(ctx context.Context, order domain.Order) (domain.Order, error)

	// Save returns ErrOrderConflict unless the stored status matches expectedStatus.
	// A missing order returns ErrOrderNotFound.
	Save(ctx context.Context, order domain.Order, expectedStatus domain.OrderStatus) error

	// Returns the order with this id.
	OrderByID(ctx context.Context, id int64) (domain.Order, error)
}

// FulfillmentRepository locks the order and saves the result of apply atomically
// with any inventory changes made by apply.
type FulfillmentRepository interface {
	OrderRepository
	Fulfill(ctx context.Context, id int64, apply func(domain.Order, InventoryRepository) (domain.Order, error)) (domain.Order, error)
}
