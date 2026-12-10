package repository

import (
	"errors"

	"gogrocery/internal/domain"
)

// ErrCartNotFound means no cart is stored for the given id.
var ErrCartNotFound = errors.New("no cart for this id")

// CartRepository stores carts. Business rules stay in the cart service.
type CartRepository interface {
	// Stores a new cart, assigns its id, and returns the stored cart.
	Create(cart domain.Cart) (domain.Cart, error)

	// Replaces the stored cart that has the same id.
	Save(cart domain.Cart) error

	// Returns the cart with this id.
	CartByID(id int64) (domain.Cart, error)

	// Returns the customer's open cart for one store.
	ActiveCartByCustomerAndStore(customerID, storeID int64) (domain.Cart, error)
}
