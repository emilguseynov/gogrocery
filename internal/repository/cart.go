// Package repository defines storage interfaces and errors shared by the services and storage backends.
package repository

import (
	"errors"

	"gogrocery/internal/domain"
)

// ErrCartNotFound means no cart is stored for the given id.
var ErrCartNotFound = errors.New("no cart for this id")

// ErrCartItemNotFound means the requested product is absent from the cart.
var ErrCartItemNotFound = errors.New("cart item not found")

// CartRepository stores carts. Business rules stay in the cart service.
type CartRepository interface {
	// Stores a new cart, assigns its id, and returns the stored cart.
	Create(cart domain.Cart) (domain.Cart, error)

	// AddItem inserts a product or increments its existing quantity atomically.
	AddItem(cartID, productID, quantity int64) error

	// SetQuantity and RemoveItem return ErrCartItemNotFound for a missing line.
	SetQuantity(cartID, productID, quantity int64) error
	RemoveItem(cartID, productID int64) error

	// ClearCart removes all lines while keeping the cart available for reuse.
	ClearCart(cartID int64) error

	// Returns the cart with this id.
	CartByID(id int64) (domain.Cart, error)

	// Returns the customer's open cart for one store.
	ActiveCartByCustomerAndStore(customerID, storeID int64) (domain.Cart, error)
}
