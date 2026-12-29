package service

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

// ErrNotDeliveryStatus means the requested status is not a delivery status.
var ErrNotDeliveryStatus = errors.New("status is not a delivery status")

// Delivery reads and updates delivery status for an order.
type Delivery struct {
	// mu covers the read, status change, and save so two updates cannot both advance.
	mu     sync.Mutex
	orders repository.OrderRepository
}

func NewDelivery(orders repository.OrderRepository) Delivery {
	return Delivery{orders: orders}
}

// Get returns the order, including its delivery status and history.
func (d *Delivery) Get(ctx context.Context, orderID int64) (domain.Order, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.orders.OrderByID(ctx, orderID)
}

// Update moves the order to OUT_FOR_DELIVERY or DELIVERED.
// The operator id is stored as the actor. Any other target is rejected
// and the order is left unchanged.
func (d *Delivery) Update(ctx context.Context, operator domain.DevOperator, orderID int64, status domain.OrderStatus) (domain.Order, error) {
	if !isDeliveryStatus(status) {
		return domain.Order{}, ErrNotDeliveryStatus
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	order, err := d.orders.OrderByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}
	expectedStatus := order.Status
	actor := strconv.FormatInt(operator.ID, 10)
	if err := order.ChangeStatus(status, actor); err != nil {
		return domain.Order{}, err
	}
	if err := d.orders.Save(ctx, order, expectedStatus); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

func isDeliveryStatus(status domain.OrderStatus) bool {
	return status == domain.OrderOutForDelivery || status == domain.OrderDelivered
}
