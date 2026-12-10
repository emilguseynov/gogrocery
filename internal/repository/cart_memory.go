package repository

import (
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
	r.carts[cartID] = cart

	return cart, nil
}

func (r *CartMemory) Save(cart domain.Cart) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.carts[cart.ID]; !ok {
		return ErrCartNotFound
	}
	r.carts[cart.ID] = cart
	return nil
}

func (r *CartMemory) CartByID(id int64) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cart, ok := r.carts[id]
	if !ok {
		return domain.Cart{}, ErrCartNotFound
	}
	return cart, nil
}

func (r *CartMemory) ActiveCartByCustomerAndStore(customerID, storeID int64) (domain.Cart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, cart := range r.carts {
		if cart.CustomerID == customerID && cart.StoreID == storeID {
			return cart, nil
		}
	}

	return domain.Cart{}, ErrCartNotFound
}
