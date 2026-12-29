package postgres_test

import (
	"errors"
	"testing"

	"gogrocery/internal/testutil"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestPostgresConstraints(t *testing.T) {
	pool := testutil.NewTestPool(t)
	_, err := pool.Exec(t.Context(), `
 INSERT INTO carts(customer_id,store_id) VALUES (1,1);
 INSERT INTO orders(customer_id,store_id,status,total_cents) VALUES (1,1,'CONFIRMED',399);
 INSERT INTO payments(order_id,amount_cents,status) VALUES (1,399,'SUCCEEDED');
 INSERT INTO inventory_movements(store_id,product_id,order_id,quantity_delta) VALUES (1,2,1,-1);`)
	if err != nil {
		t.Fatal(err)
	}
	const (
		unique     = "23505"
		check      = "23514"
		foreignKey = "23503"
	)
	for _, tc := range []struct{ name, code, sql string }{
		{"duplicate cart", unique, "INSERT INTO carts(customer_id,store_id) VALUES (1,1)"},
		{"unknown product", foreignKey, "INSERT INTO cart_items(cart_id,product_id,quantity) VALUES (1,999,1)"},
		{"zero quantity", check, "INSERT INTO cart_items(cart_id,product_id,quantity) VALUES (1,2,0)"},
		{"negative inventory", check, "UPDATE inventory SET quantity=-1 WHERE store_id=1 AND product_id=2"},
		{"excess fulfillment", check, `INSERT INTO order_items(order_id,product_id,name,measure_unit,quantity,fulfilled_quantity,price_cents)
 VALUES (1,2,'Milk','each',1,2,399)`},
		{"duplicate movement", unique, "INSERT INTO inventory_movements(store_id,product_id,order_id,quantity_delta) VALUES (1,2,1,-1)"},
		{"positive deduction", check, "INSERT INTO inventory_movements(store_id,product_id,order_id,quantity_delta) VALUES (1,1,1,1)"},
		{"unchanged status", check, "INSERT INTO order_status_history(order_id,from_status,to_status) VALUES (1,'CONFIRMED','CONFIRMED')"},
		{"duplicate payment", unique, "INSERT INTO payments(order_id,amount_cents,status) VALUES (1,399,'SUCCEEDED')"},
		{"zero capture", check, "INSERT INTO payment_transactions(payment_id,type,amount_cents) VALUES (1,'CAPTURE',0)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pool.Exec(t.Context(), tc.sql)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
				t.Fatalf("expected SQLSTATE %s, got %v", tc.code, err)
			}
		})
	}
}
