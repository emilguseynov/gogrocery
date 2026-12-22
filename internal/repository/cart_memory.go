package repository

import (
	"slices"
	"sync"

	"gogrocery/internal/domain"
)

// CartMemory is the process-local cart store.
type CartMemory struct {
	mu     sync.Mutex
	nextId int64
	carts  map[int64]domain.Cart
}

func NewCartMemory() *CartMemory {
	return &CartMemory{nextId: 1, carts: make(map[int64]domain.Cart)}
}

func (r *CartMemory) Create(cart domain.Cart) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cartID := r.nextId
	r.nextId++

	cart.ID = cartID
	r.carts[cartID] = cloneCart(cart)

	return cart, nil
}

func (r *CartMemory) AddItem(cartID, productID, quantity int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cart, ok := r.carts[cartID]
	if !ok {
		return ErrCartNotFound
	}
	if i := itemIndex(cart.Items, productID); i >= 0 {
		cart.Items[i].Quantity += quantity
	} else {
		cart.Items = append(cart.Items, domain.CartItem{ProductID: productID, Quantity: quantity})
	}
	r.carts[cartID] = cart
	return nil
}

func (r *CartMemory) SetQuantity(cartID, productID, quantity int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	items := r.carts[cartID].Items
	i := itemIndex(items, productID)
	if i < 0 {
		return ErrCartItemNotFound
	}
	items[i].Quantity = quantity
	return nil
}

func (r *CartMemory) RemoveItem(cartID, productID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cart := r.carts[cartID]
	i := itemIndex(cart.Items, productID)
	if i < 0 {
		return ErrCartItemNotFound
	}
	cart.Items = slices.Delete(cart.Items, i, i+1)
	r.carts[cartID] = cart
	return nil
}

func (r *CartMemory) ClearCart(cartID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if cart, ok := r.carts[cartID]; ok {
		cart.Items = nil
		r.carts[cartID] = cart
	}
	return nil
}

func (r *CartMemory) CartByID(id int64) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cart, ok := r.carts[id]
	if !ok {
		return domain.Cart{}, ErrCartNotFound
	}
	return cloneCart(cart), nil
}

func (r *CartMemory) ActiveCartByCustomerAndStore(customerID, storeID int64) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, cart := range r.carts {
		if cart.CustomerID == customerID && cart.StoreID == storeID {
			return cloneCart(cart), nil
		}
	}

	return domain.Cart{}, ErrCartNotFound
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
