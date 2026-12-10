package domain

// Cart is one customer's active cart for a single store.
type Cart struct {
	ID         int64
	CustomerID int64
	StoreID    int64
	Items      []CartItem
}

// CartItem is a product the customer has put in a cart.
// The current price comes from the catalog, not from this value.
type CartItem struct {
	ProductID int64
	Quantity  int64
}
