package repository

import (
	"sync"

	"gogrocery/internal/domain"
)

// OrderMemory is the process-local order store.
type OrderMemory struct {
	mu     sync.Mutex
	nextID int64
	orders map[int64]domain.Order
}

func NewOrderMemory() *OrderMemory {
	return &OrderMemory{nextID: 1, orders: make(map[int64]domain.Order)}
}

func (r *OrderMemory) Create(order domain.Order) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	order.ID = r.nextID
	r.nextID++
	r.orders[order.ID] = order
	return order, nil
}

func (r *OrderMemory) Save(order domain.Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.orders[order.ID]; !ok {
		return ErrOrderNotFound
	}
	r.orders[order.ID] = order
	return nil
}

func (r *OrderMemory) OrderByID(id int64) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	order, ok := r.orders[id]
	if !ok {
		return domain.Order{}, ErrOrderNotFound
	}
	return order, nil
}
