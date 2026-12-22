package repository

import (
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
	Create(order domain.Order) (domain.Order, error)

	// Save returns ErrOrderConflict unless the stored status matches expectedStatus.
	// A missing order returns ErrOrderNotFound.
	Save(order domain.Order, expectedStatus domain.OrderStatus) error

	// Returns the order with this id.
	OrderByID(id int64) (domain.Order, error)
}
