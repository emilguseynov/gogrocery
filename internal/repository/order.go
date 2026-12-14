package repository

import (
	"errors"

	"gogrocery/internal/domain"
)

// ErrOrderNotFound means no order is stored for the given id.
var ErrOrderNotFound = errors.New("no order for this id")

// OrderRepository stores orders. Business rules stay in the cart service.
type OrderRepository interface {
	// Stores a new order, assigns its id, and returns the stored order.
	Create(order domain.Order) (domain.Order, error)

	// Replaces the stored order that has the same id.
	Save(order domain.Order) error

	// Returns the order with this id.
	OrderByID(id int64) (domain.Order, error)
}
