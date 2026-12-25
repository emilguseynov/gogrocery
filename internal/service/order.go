package service

import (
	"context"
	"errors"
	"strconv"

	"gogrocery/internal/domain"
)

var (
	ErrOrderNotAtStore   = errors.New("order is not at this store")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrNothingToFulfill  = errors.New("nothing to fulfill")
)

// StartProcessing moves a PLACED order at the employee's store to STORE_PROCESSING.
// The employee id is recorded as the actor. A different store and any later status
// are rejected without writing the order.
func (s *Cart) StartProcessing(employee domain.DevEmployee, orderID int64) (domain.Order, error) {
	order, err := s.orders.OrderByID(orderID)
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
	if err := s.orders.Save(order, expectedStatus); err != nil {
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
	s.mu.Lock()
	defer s.mu.Unlock()

	order, err := s.orders.OrderByID(orderID)
	if err != nil {
		return domain.Order{}, err
	}
	expectedStatus := order.Status
	if order.StoreID != employee.StoreID {
		return domain.Order{}, ErrOrderNotAtStore
	}
	if order.Status != domain.OrderStoreProcessing {
		return domain.Order{}, domain.ErrStatusChangeNotAllowed
	}

	items := make([]domain.OrderItem, len(order.Items))
	copy(items, order.Items)
	planned := make([]int64, len(items))
	var total int64
	for i := range items {
		planned[i], err = availableFulfillment(ctx, s.catalog, order.StoreID, items[i].ProductID, items[i].Quantity)
		if err != nil {
			return domain.Order{}, err
		}
		total += planned[i] * items[i].PriceCents
	}
	if total <= 0 {
		return domain.Order{}, ErrNothingToFulfill
	}
	for i := range items {
		if planned[i] == 0 {
			continue
		}
		ok, err := s.catalog.Deduct(ctx, order.StoreID, items[i].ProductID, planned[i])
		if err != nil {
			return domain.Order{}, err
		}
		if !ok {
			return domain.Order{}, ErrInsufficientStock
		}
		items[i].FulfilledQuantity = planned[i]
	}
	order.Items = items
	order.TotalCents = total
	if err := order.ChangeStatus(domain.OrderConfirmed, strconv.FormatInt(employee.ID, 10)); err != nil {
		return domain.Order{}, err
	}
	if err := s.orders.Save(order, expectedStatus); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

// availableFulfillment is how many requested units current stock can supply.
func availableFulfillment(ctx context.Context, catalog *Catalog, storeID, productID, requested int64) (int64, error) {
	if requested <= 0 {
		return 0, nil
	}
	offer, ok, err := catalog.Offer(ctx, storeID, productID)
	if err != nil {
		return 0, err
	}
	if !ok || offer.Quantity <= 0 {
		return 0, nil
	}
	if requested < offer.Quantity {
		return requested, nil
	}
	return offer.Quantity, nil
}
