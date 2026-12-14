package domain

// OrderStatus is the current state of an order.
type OrderStatus string

const (
	OrderPlaced OrderStatus = "PLACED"
)

// Order is a checkout snapshot. Item names, units, quantities, and prices
// stay as they were when the order was placed.
type Order struct {
	ID         int64
	CustomerID int64
	StoreID    int64
	Status     OrderStatus
	Items      []OrderItem
	TotalCents int64
}

// OrderItem is the product the customer requested, with its price at checkout.
type OrderItem struct {
	ProductID  int64
	Name       string
	Unit       Unit
	Quantity   int64
	PriceCents int64
}
