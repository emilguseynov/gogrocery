package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository/postgres"
	"gogrocery/internal/testutil"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkoutCart(t *testing.T, pool *pgxpool.Pool) domain.Cart {
	t.Helper()
	cart, err := postgres.NewCart(pool).Create(t.Context(), domain.Cart{
		CustomerID: 1, StoreID: 1,
		Items: []domain.CartItem{{ProductID: 2, Quantity: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return cart
}

func postCheckout(ctx context.Context, router http.Handler, cartID int64) int {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("/carts/%d/checkout", cartID), nil)
	req.Header.Set("X-Dev-Customer-Id", "1")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code
}

// Each successful checkout of the single-line cart writes one row in each table.
func checkCheckoutRows(t *testing.T, pool *pgxpool.Pool, want int) {
	t.Helper()
	var orders, items, history int
	err := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM orders),
		       (SELECT count(*) FROM order_items),
		       (SELECT count(*) FROM order_status_history)`).Scan(&orders, &items, &history)
	if err != nil {
		t.Fatal(err)
	}
	if orders != want || items != want || history != want {
		t.Fatalf("orders=%d items=%d history=%d, want %d each", orders, items, history, want)
	}
}

func TestPostgresCheckoutRollback(t *testing.T) {
	pool := testutil.NewTestPool(t)
	router := NewPostgresRouter(pool)
	cart := checkoutCart(t, pool)
	// Fail the last write, after the order, items and history have been inserted.
	_, err := pool.Exec(t.Context(), `
		CREATE FUNCTION reject_clear() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'cart clearing failed';
		END; $$;
		CREATE TRIGGER reject_clear BEFORE DELETE ON cart_items
		FOR EACH ROW EXECUTE FUNCTION reject_clear()`)
	if err != nil {
		t.Fatal(err)
	}
	if code := postCheckout(t.Context(), router, cart.ID); code != http.StatusInternalServerError {
		t.Fatalf("checkout got HTTP %d, want 500", code)
	}
	checkCheckoutRows(t, pool, 0)
	got, err := postgres.NewCart(pool).CartByID(t.Context(), cart.ID)
	if err != nil || !reflect.DeepEqual(got, cart) {
		t.Fatalf("cart after rollback: %+v, %v", got, err)
	}
	if _, err := pool.Exec(t.Context(), "DROP TRIGGER reject_clear ON cart_items"); err != nil {
		t.Fatal(err)
	}
	if code := postCheckout(t.Context(), router, cart.ID); code != http.StatusCreated {
		t.Fatalf("retry got HTTP %d, want 201", code)
	}
	checkCheckoutRows(t, pool, 1)
}

func TestPostgresCheckoutConcurrent(t *testing.T) {
	pool := testutil.NewTestPool(t)
	cart := checkoutCart(t, pool)
	routers := []http.Handler{NewPostgresRouter(pool), NewPostgresRouter(pool)}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	const requests = 20
	start := make(chan struct{})
	results := make(chan int, requests)
	for i := range requests {
		go func() {
			<-start
			results <- postCheckout(ctx, routers[i%len(routers)], cart.ID)
		}()
	}
	close(start)
	var created int
	for range requests {
		switch code := <-results; code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
		default:
			t.Errorf("unexpected HTTP %d", code)
		}
	}
	if created != 1 {
		t.Fatalf("got %d successful checkouts, want 1", created)
	}
	checkCheckoutRows(t, pool, 1)
	got, err := postgres.NewCart(pool).CartByID(t.Context(), cart.ID)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("expected empty cart after checkout, got %+v, %v", got, err)
	}
}

func TestPostgresCheckoutPreservesInventory(t *testing.T) {
	pool := testutil.NewTestPool(t)
	cart := checkoutCart(t, pool)
	checkMilk(t, pool, 12, 0)
	if code := postCheckout(t.Context(), NewPostgresRouter(pool), cart.ID); code != http.StatusCreated {
		t.Fatalf("checkout got HTTP %d, want 201", code)
	}
	checkCheckoutRows(t, pool, 1)
	checkMilk(t, pool, 12, 0)
}
