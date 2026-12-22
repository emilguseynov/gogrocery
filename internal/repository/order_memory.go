package repository

import (
	"slices"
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
	r.orders[order.ID] = cloneOrder(order)
	return order, nil
}

func (r *OrderMemory) Save(order domain.Order, expectedStatus domain.OrderStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.orders[order.ID]
	if !ok {
		return ErrOrderNotFound
	}
	if stored.Status != expectedStatus {
		return ErrOrderConflict
	}
	r.orders[order.ID] = cloneOrder(order)
	return nil
}

func (r *OrderMemory) OrderByID(id int64) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	order, ok := r.orders[id]
	if !ok {
		return domain.Order{}, ErrOrderNotFound
	}
	return cloneOrder(order), nil
}

// cloneOrder keeps unsaved changes to items and history private to the caller.
func cloneOrder(order domain.Order) domain.Order {
	order.Items = slices.Clone(order.Items)
	order.StatusChanges = slices.Clone(order.StatusChanges)
	return order
}
