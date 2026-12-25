// Package memory provides process-local repositories for the API and tests.
package memory

import (
	"slices"
	"sync"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

// Cart is the process-local cart store.
type Cart struct {
	mu     sync.Mutex
	nextID int64
	carts  map[int64]domain.Cart
}

var _ repository.CartRepository = (*Cart)(nil)

// NewCart creates an empty cart repository.
func NewCart() *Cart {
	return &Cart{nextID: 1, carts: make(map[int64]domain.Cart)}
}

func (r *Cart) Create(cart domain.Cart) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cartID := r.nextID
	r.nextID++

	cart.ID = cartID
	r.carts[cartID] = cloneCart(cart)

	return cart, nil
}

func (r *Cart) AddItem(cartID, productID, quantity int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cart, ok := r.carts[cartID]
	if !ok {
		return repository.ErrCartNotFound
	}
	if i := itemIndex(cart.Items, productID); i >= 0 {
		cart.Items[i].Quantity += quantity
	} else {
		cart.Items = append(cart.Items, domain.CartItem{ProductID: productID, Quantity: quantity})
	}
	r.carts[cartID] = cart
	return nil
}

func (r *Cart) SetQuantity(cartID, productID, quantity int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	items := r.carts[cartID].Items
	i := itemIndex(items, productID)
	if i < 0 {
		return repository.ErrCartItemNotFound
	}
	items[i].Quantity = quantity
	return nil
}

func (r *Cart) RemoveItem(cartID, productID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cart := r.carts[cartID]
	i := itemIndex(cart.Items, productID)
	if i < 0 {
		return repository.ErrCartItemNotFound
	}
	cart.Items = slices.Delete(cart.Items, i, i+1)
	r.carts[cartID] = cart
	return nil
}

func (r *Cart) ClearCart(cartID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if cart, ok := r.carts[cartID]; ok {
		cart.Items = nil
		r.carts[cartID] = cart
	}
	return nil
}

func (r *Cart) CartByID(id int64) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cart, ok := r.carts[id]
	if !ok {
		return domain.Cart{}, repository.ErrCartNotFound
	}
	return cloneCart(cart), nil
}

func (r *Cart) ActiveCartByCustomerAndStore(customerID, storeID int64) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, cart := range r.carts {
		if cart.CustomerID == customerID && cart.StoreID == storeID {
			return cloneCart(cart), nil
		}
	}

	return domain.Cart{}, repository.ErrCartNotFound
}

func itemIndex(items []domain.CartItem, productID int64) int {
	return slices.IndexFunc(items, func(item domain.CartItem) bool {
		return item.ProductID == productID
	})
}

// cloneCart keeps callers from sharing the repository's mutable item slice.
func cloneCart(cart domain.Cart) domain.Cart {
	cart.Items = slices.Clone(cart.Items)
	return cart
}
