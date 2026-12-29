package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type inventory struct {
	ctx context.Context
	tx  pgx.Tx
}

func (r inventory) LockStock(storeID int64, productIDs []int64) (map[int64]int64, error) {
	// Every order takes overlapping locks in the same product order.
	rows, err := r.tx.Query(r.ctx, `
		SELECT i.product_id, i.quantity
		FROM inventory i JOIN store_products sp USING (store_id, product_id)
		WHERE i.store_id = $1 AND i.product_id = ANY($2::bigint[]) AND sp.is_active
		ORDER BY i.product_id
		FOR UPDATE OF i`, storeID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("lock inventory: %w", err)
	}
	defer rows.Close()
	stock := make(map[int64]int64, len(productIDs))
	for rows.Next() {
		var id, quantity int64
		if err := rows.Scan(&id, &quantity); err != nil {
			return nil, err
		}
		stock[id] = quantity
	}
	return stock, rows.Err()
}

func (r inventory) Deduct(storeID, productID, orderID, quantity int64) (bool, error) {
	tag, err := r.tx.Exec(r.ctx, `
		WITH deducted AS (
			UPDATE inventory SET quantity = quantity - $4
			WHERE store_id = $1 AND product_id = $2 AND quantity >= $4 AND $4 > 0
			RETURNING store_id, product_id
		)
		INSERT INTO inventory_movements (store_id, product_id, order_id, quantity_delta)
		SELECT store_id, product_id, $3, -$4 FROM deducted`, storeID, productID, orderID, quantity)
	if err != nil {
		return false, fmt.Errorf("deduct product %d for order %d: %w", productID, orderID, err)
	}
	return tag.RowsAffected() == 1, nil
}
