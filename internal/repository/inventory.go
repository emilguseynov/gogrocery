package repository

// InventoryRepository operates inside the caller's transaction.
type InventoryRepository interface {
	// LockStock returns available quantities by product ID. Missing products have zero stock.
	LockStock(storeID int64, productIDs []int64) (map[int64]int64, error)
	// Deduct records the movement with the deduction. False means insufficient stock.
	Deduct(storeID, productID, orderID, quantity int64) (bool, error)
}
