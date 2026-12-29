package memory

import (
	"context"
	"slices"
	"sync"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

// Order is the process-local order store.
type Order struct {
	mu     sync.Mutex
	nextID int64
	orders map[int64]domain.Order
}

var _ repository.OrderRepository = (*Order)(nil)

// NewOrder creates an empty order repository.
func NewOrder() *Order {
	return &Order{nextID: 1, orders: make(map[int64]domain.Order)}
}

func (r *Order) Create(ctx context.Context, order domain.Order) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Order{}, err
	}

	order.ID = r.nextID
	r.nextID++
	r.orders[order.ID] = cloneOrder(order)
	return order, nil
}

func (r *Order) Save(ctx context.Context, order domain.Order, expectedStatus domain.OrderStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	stored, ok := r.orders[order.ID]
	if !ok {
		return repository.ErrOrderNotFound
	}
	if stored.Status != expectedStatus {
		return repository.ErrOrderConflict
	}
	r.orders[order.ID] = cloneOrder(order)
	return nil
}

func (r *Order) OrderByID(ctx context.Context, id int64) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Order{}, err
	}

	order, ok := r.orders[id]
	if !ok {
		return domain.Order{}, repository.ErrOrderNotFound
	}
	return cloneOrder(order), nil
}

// cloneOrder keeps unsaved changes to items and history private to the caller.
func cloneOrder(order domain.Order) domain.Order {
	order.Items = slices.Clone(order.Items)
	order.StatusChanges = slices.Clone(order.StatusChanges)
	return order
}
