package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository/postgres"
	"gogrocery/internal/testutil"

	"github.com/jackc/pgx/v5/pgxpool"
)

func processingOrder(t *testing.T, pool *pgxpool.Pool, milk int64) domain.Order {
	t.Helper()
	order := domain.Order{CustomerID: 1, StoreID: 1, TotalCents: milk*100 + 500,
		Items: []domain.OrderItem{
			{ProductID: 2, Name: "Milk", Unit: "each", Quantity: milk, PriceCents: 100},
			{ProductID: 3, Name: "Eggs", Unit: "each", Quantity: 1, PriceCents: 500},
		}}
	if err := order.ChangeStatus(domain.OrderPlaced, "1"); err != nil {
		t.Fatal(err)
	}
	if err := order.ChangeStatus(domain.OrderStoreProcessing, "2"); err != nil {
		t.Fatal(err)
	}
	saved, err := postgres.NewOrder(pool).Create(t.Context(), order)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func postFulfillment(ctx context.Context, router http.Handler, id int64) int {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("/orders/%d/fulfillment", id), nil)
	req.Header.Set("X-Dev-Employee-Id", "2")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code
}

func checkMilk(t *testing.T, pool *pgxpool.Pool, remaining, movements int) {
	t.Helper()
	var stock, delta, count, confirmations int
	err := pool.QueryRow(t.Context(), `
		SELECT quantity, (SELECT COALESCE(sum(quantity_delta),0) FROM inventory_movements),
			(SELECT count(*) FROM inventory_movements),
			(SELECT count(*) FROM order_status_history WHERE to_status = 'CONFIRMED' AND actor_id = 2)
		FROM inventory WHERE store_id = 1 AND product_id = 2`).Scan(&stock, &delta, &count, &confirmations)
	if err != nil {
		t.Fatal(err)
	}
	if stock != remaining || delta != remaining-12 || count != movements || confirmations != movements {
		t.Fatalf("stock=%d delta=%d movements=%d confirmations=%d", stock, delta, count, confirmations)
	}
}

func TestPostgresFulfillmentRollback(t *testing.T) {
	pool := testutil.NewTestPool(t)
	router := NewPostgresRouter(pool)
	order := processingOrder(t, pool, 15)
	// Fail the last write, after the stock, movement, order and item updates.
	_, err := pool.Exec(t.Context(), `ALTER TABLE order_status_history ADD CONSTRAINT reject_confirmation CHECK (to_status <> 'CONFIRMED')`)
	if err != nil {
		t.Fatal(err)
	}
	if code := postFulfillment(t.Context(), router, order.ID); code != 500 {
		t.Fatalf("got %d, want 500", code)
	}
	checkMilk(t, pool, 12, 0)
	got, err := postgres.NewOrder(pool).OrderByID(t.Context(), order.ID)
	if err != nil || !reflect.DeepEqual(got, order) {
		t.Fatalf("after rollback: %+v, %v", got, err)
	}
	if _, err := pool.Exec(t.Context(), "ALTER TABLE order_status_history DROP CONSTRAINT reject_confirmation"); err != nil {
		t.Fatal(err)
	}
	if code := postFulfillment(t.Context(), router, order.ID); code != 200 {
		t.Fatalf("retry got %d", code)
	}
	checkMilk(t, pool, 0, 1)
	got, err = postgres.NewOrder(pool).OrderByID(t.Context(), order.ID)
	if err != nil || got.Status != domain.OrderConfirmed || got.TotalCents != 1200 || len(got.Items) != 2 || got.Items[0].Quantity != 15 || got.Items[0].FulfilledQuantity != 12 || got.Items[1].FulfilledQuantity != 0 {
		t.Fatalf("partial fulfillment: %+v, %v", got, err)
	}
}

func TestPostgresFulfillmentConcurrent(t *testing.T) {
	for _, tc := range []struct {
		name      string
		sameOrder bool
		successes int
	}{{"same order", true, 1}, {"competing orders", false, 6}} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testutil.NewTestPool(t)
			routers := []http.Handler{NewPostgresRouter(pool), NewPostgresRouter(pool)}
			ids := make([]int64, 20)
			for i := range ids {
				if i == 0 || !tc.sameOrder {
					ids[i] = processingOrder(t, pool, 2).ID
				} else {
					ids[i] = ids[0]
				}
			}
			start := make(chan struct{})
			results := make(chan int, len(ids))
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			for i, id := range ids {
				go func() {
					<-start
					results <- postFulfillment(ctx, routers[i%2], id)
				}()
			}
			close(start)
			var successes int
			for range ids {
				switch code := <-results; code {
				case 200:
					successes++
				case 409:
				default:
					t.Errorf("unexpected HTTP %d", code)
				}
			}
			if successes != tc.successes {
				t.Fatalf("got %d successes, want %d", successes, tc.successes)
			}
			checkMilk(t, pool, 12-2*successes, successes)
		})
	}
}

func TestPostgresFulfillmentAfterCheckout(t *testing.T) {
	pool := testutil.NewTestPool(t)
	router := NewPostgresRouter(pool)
	for _, step := range []struct{ path, body string }{
		{"/carts", `{"storeId":1}`},
		{"/carts/1/items", `{"productId":2,"quantity":2}`},
		{"/carts/1/checkout", ""},
		{"/orders/1/processing", ""},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, step.path, strings.NewReader(step.body))
		req.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(step.path, "/carts") {
			req.Header.Set("X-Dev-Customer-Id", "1")
		} else {
			req.Header.Set("X-Dev-Employee-Id", "2")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code/100 != 2 {
			t.Fatalf("%s: %d %s", step.path, rec.Code, rec.Body.String())
		}
	}
	orders := postgres.NewOrder(pool)
	before, err := orders.OrderByID(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE inventory SET quantity=0 WHERE store_id=1 AND product_id=2"); err != nil {
		t.Fatal(err)
	}
	if code := postFulfillment(t.Context(), router, 1); code != 409 {
		t.Fatalf("no stock: HTTP %d", code)
	}
	after, err := orders.OrderByID(t.Context(), 1)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("order changed: %+v, %v", after, err)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE inventory SET quantity=12 WHERE store_id=1 AND product_id=2"); err != nil {
		t.Fatal(err)
	}
	checkMilk(t, pool, 12, 0)
	if code := postFulfillment(t.Context(), router, 1); code != 200 {
		t.Fatalf("after restock: HTTP %d", code)
	}
	checkMilk(t, pool, 10, 1)
}
