package service

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

var (
	ErrOrderNotAtStore   = errors.New("order is not at this store")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrNothingToFulfill  = errors.New("nothing to fulfill")
)

// StartProcessing moves a PLACED order at the employee's store to STORE_PROCESSING.
// The employee id is recorded as the actor. A different store and any later status
// are rejected without writing the order.
func (s *Cart) StartProcessing(ctx context.Context, employee domain.DevEmployee, orderID int64) (domain.Order, error) {
	order, err := s.orders.OrderByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}

	expectedStatus := order.Status

	if order.StoreID != employee.StoreID {
		return domain.Order{}, ErrOrderNotAtStore
	}
	actor := strconv.FormatInt(employee.ID, 10)
	if err := order.ChangeStatus(domain.OrderStoreProcessing, actor); err != nil {
		return domain.Order{}, err
	}
	if err := s.orders.Save(ctx, order, expectedStatus); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

// Fulfill fills each requested line up to the stock on hand and deducts that
// stock once. The total becomes fulfilled quantity times the copied price.
// A STORE_PROCESSING order moves to CONFIRMED with the employee id as the actor.
// When that total would be zero, the order and the stock stay as they are.
// A later call does not deduct again.
func (s *Cart) Fulfill(ctx context.Context, employee domain.DevEmployee, orderID int64) (domain.Order, error) {
	if s.fulfillment != nil {
		return s.fulfillment.Fulfill(ctx, orderID, func(order domain.Order, inventory repository.InventoryRepository) (domain.Order, error) {
			return fulfillOrder(employee, order, inventory)
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	order, err := s.orders.OrderByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}
	// In memory, stock deductions cannot roll back. Finish all writes together.
	if err := ctx.Err(); err != nil {
		return domain.Order{}, err
	}
	ctx = context.WithoutCancel(ctx)
	result, err := fulfillOrder(employee, order, memoryInventory{ctx, s.catalog})
	if err != nil {
		return domain.Order{}, err
	}
	if err := s.orders.Save(ctx, result, domain.OrderStoreProcessing); err != nil {
		return domain.Order{}, err
	}
	return result, nil
}

func fulfillOrder(employee domain.DevEmployee, order domain.Order, inventory repository.InventoryRepository) (domain.Order, error) {
	if order.StoreID != employee.StoreID {
		return domain.Order{}, ErrOrderNotAtStore
	}
	if order.Status != domain.OrderStoreProcessing {
		return domain.Order{}, domain.ErrStatusChangeNotAllowed
	}

	ids := make([]int64, len(order.Items))
	for i, item := range order.Items {
		ids[i] = item.ProductID
	}
	stock, err := inventory.LockStock(order.StoreID, ids)
	if err != nil {
		return domain.Order{}, err
	}
	order.Items = slices.Clone(order.Items)
	order.TotalCents = 0
	for i := range order.Items {
		item := &order.Items[i]
		item.FulfilledQuantity = min(item.Quantity, stock[item.ProductID])
		order.TotalCents += item.FulfilledQuantity * item.PriceCents
	}
	if order.TotalCents <= 0 {
		return domain.Order{}, ErrNothingToFulfill
	}
	if err := order.ChangeStatus(domain.OrderConfirmed, strconv.FormatInt(employee.ID, 10)); err != nil {
		return domain.Order{}, err
	}
	for _, item := range order.Items {
		if item.FulfilledQuantity == 0 {
			continue
		}
		ok, err := inventory.Deduct(order.StoreID, item.ProductID, order.ID, item.FulfilledQuantity)
		if err != nil {
			return domain.Order{}, err
		}
		if !ok {
			return domain.Order{}, ErrInsufficientStock
		}
	}
	return order, nil
}

// memoryInventory is used only while Cart.mu is held.
type memoryInventory struct {
	ctx     context.Context
	catalog *Catalog
}

func (m memoryInventory) LockStock(storeID int64, ids []int64) (map[int64]int64, error) {
	stock := make(map[int64]int64, len(ids))
	for _, id := range ids {
		offer, ok, err := m.catalog.Offer(m.ctx, storeID, id)
		if err != nil {
			return nil, err
		}
		if ok && offer.Quantity > 0 {
			stock[id] = offer.Quantity
		}
	}
	return stock, nil
}

func (m memoryInventory) Deduct(storeID, productID, _, quantity int64) (bool, error) {
	return m.catalog.Deduct(m.ctx, storeID, productID, quantity)
}
