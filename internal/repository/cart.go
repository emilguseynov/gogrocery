// Package repository defines storage interfaces and errors shared by the services and storage backends.
package repository

import (
	"context"
	"errors"

	"gogrocery/internal/domain"
)

// ErrCartExists indicates a duplicate create attempt.
var ErrCartExists = errors.New("cart already exists for this customer and store")

// ErrCartNotFound means no cart is stored for the given id.
var ErrCartNotFound = errors.New("no cart for this id")

// ErrCartItemNotFound means the requested product is absent from the cart.
var ErrCartItemNotFound = errors.New("cart item not found")

// CartRepository stores carts. Business rules stay in the cart service.
type CartRepository interface {
	// Stores a new cart, assigns its id, and returns the stored cart.
	Create(ctx context.Context, cart domain.Cart) (domain.Cart, error)

	// AddItem inserts a product or increments its existing quantity atomically.
	AddItem(ctx context.Context, cartID, productID, quantity int64) error

	// SetQuantity and RemoveItem return ErrCartItemNotFound for a missing line.
	SetQuantity(ctx context.Context, cartID, productID, quantity int64) error
	RemoveItem(ctx context.Context, cartID, productID int64) error

	// ClearCart removes all lines while keeping the cart available for reuse.
	ClearCart(ctx context.Context, cartID int64) error

	// Returns the cart with this id.
	CartByID(ctx context.Context, id int64) (domain.Cart, error)

	// Returns the customer's open cart for one store.
	ActiveCartByCustomerAndStore(ctx context.Context, customerID, storeID int64) (domain.Cart, error)
}

type CheckoutRepository interface {
	CartRepository
	Checkout(
		ctx context.Context,
		cartID int64,
		build func(domain.Cart, CatalogRepository) (domain.Order, error),
	) (domain.Order, error)
}
