package service

import (
	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

// Cart is the cart and checkout use cases.
type Cart struct {
	carts   repository.CartRepository
	catalog *Catalog
}

func NewCart(carts repository.CartRepository, catalog *Catalog) Cart {
	return Cart{carts: carts, catalog: catalog}
}

// Active returns the customer's open cart for the store.
// It returns an error when that cart does not exist.
func (s *Cart) Active(customerID, storeID int64) (domain.Cart, error) {
	panic("not implemented")
}

// Get returns one cart when it belongs to the customer.
func (s *Cart) Get(customerID, cartID int64) (domain.Cart, error) {
	panic("not implemented")
}

// AddItem adds a product to the customer's cart.
func (s *Cart) AddItem(customerID, cartID, productID, quantity int64) (domain.Cart, error) {
	panic("not implemented")
}

// SetQuantity changes how many units of a product are in the cart.
func (s *Cart) SetQuantity(customerID, cartID, productID, quantity int64) (domain.Cart, error) {
	panic("not implemented")
}

// RemoveItem removes a product from the cart.
func (s *Cart) RemoveItem(customerID, cartID, productID int64) (domain.Cart, error) {
	panic("not implemented")
}

// Checkout turns the customer's cart into an order.
func (s *Cart) Checkout(customerID, cartID int64) error {
	panic("not implemented")
}
