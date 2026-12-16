package domain

import "errors"

// OrderStatus is the current state of an order.
type OrderStatus string

const (
	OrderPlaced           OrderStatus = "PLACED"
	OrderStoreProcessing  OrderStatus = "STORE_PROCESSING"
	OrderConfirmed        OrderStatus = "CONFIRMED"
	OrderAwaitingPayment  OrderStatus = "AWAITING_PAYMENT"
	OrderReadyForDelivery OrderStatus = "READY_FOR_DELIVERY"
	OrderOutForDelivery   OrderStatus = "OUT_FOR_DELIVERY"
	OrderDelivered        OrderStatus = "DELIVERED"
	OrderCancelled        OrderStatus = "CANCELLED"
	OrderPaymentFailed    OrderStatus = "PAYMENT_FAILED"
)

// ErrStatusChangeNotAllowed means this order cannot move to the requested status.
var ErrStatusChangeNotAllowed = errors.New("status change is not allowed")

// OrderStatusChange is one accepted status move and who made it, when known.
type OrderStatusChange struct {
	From  OrderStatus
	To    OrderStatus
	Actor string
}

// Order is a checkout snapshot. Item names, units, quantities, and prices
// stay as they were when the order was placed.
type Order struct {
	ID            int64
	CustomerID    int64
	StoreID       int64
	Status        OrderStatus
	StatusChanges []OrderStatusChange
	Items         []OrderItem
	TotalCents    int64
}

// ChangeStatus is the only way an order changes status.
// A new order can only become PLACED. After that the forward path is
// STORE_PROCESSING, CONFIRMED, AWAITING_PAYMENT, READY_FOR_DELIVERY,
// OUT_FOR_DELIVERY, then DELIVERED. CANCELLED is allowed from PLACED
// through READY_FOR_DELIVERY. PAYMENT_FAILED is allowed only from
// AWAITING_PAYMENT. DELIVERED, CANCELLED, and PAYMENT_FAILED have no exits.
// A rejected move leaves status and history unchanged. An empty actor stays empty.
func (o *Order) ChangeStatus(next OrderStatus, actor string) error {
	if !statusChangeAllowed(o.Status, next) {
		return ErrStatusChangeNotAllowed
	}
	from := o.Status
	o.Status = next
	o.StatusChanges = append(o.StatusChanges, OrderStatusChange{
		From:  from,
		To:    next,
		Actor: actor,
	})
	return nil
}

func statusChangeAllowed(from, next OrderStatus) bool {
	if from == "" {
		return next == OrderPlaced
	}
	if next == OrderCancelled {
		switch from {
		case OrderPlaced, OrderStoreProcessing, OrderConfirmed, OrderAwaitingPayment, OrderReadyForDelivery:
			return true
		default:
			return false
		}
	}
	if next == OrderPaymentFailed {
		return from == OrderAwaitingPayment
	}
	return nextForwardStatus(from) == next
}

func nextForwardStatus(from OrderStatus) OrderStatus {
	switch from {
	case OrderPlaced:
		return OrderStoreProcessing
	case OrderStoreProcessing:
		return OrderConfirmed
	case OrderConfirmed:
		return OrderAwaitingPayment
	case OrderAwaitingPayment:
		return OrderReadyForDelivery
	case OrderReadyForDelivery:
		return OrderOutForDelivery
	case OrderOutForDelivery:
		return OrderDelivered
	default:
		return ""
	}
}

// OrderItem is the product the customer requested, with its price at checkout.
// Quantity stays the requested amount. FulfilledQuantity is how many of those
// units the store supplied. It stays 0 until the order is confirmed. After
// confirmation, the shortfall is Quantity minus FulfilledQuantity.
type OrderItem struct {
	ProductID         int64
	Name              string
	Unit              Unit
	Quantity          int64
	FulfilledQuantity int64
	PriceCents        int64
}
