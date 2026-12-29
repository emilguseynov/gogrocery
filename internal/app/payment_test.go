package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository/postgres"
	"gogrocery/internal/testutil"

	"github.com/jackc/pgx/v5/pgxpool"
)

func confirmedOrder(t *testing.T, pool *pgxpool.Pool) domain.Order {
	t.Helper()
	order := processingOrder(t, pool, 2)
	if code := postFulfillment(t.Context(), NewPostgresRouter(pool), order.ID); code != http.StatusOK {
		t.Fatalf("fulfillment returned HTTP %d", code)
	}
	confirmed, err := postgres.NewOrder(pool).OrderByID(t.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	return confirmed
}

func postPayment(ctx context.Context, router http.Handler, id int64, succeed bool) int {
	body := strings.NewReader(fmt.Sprintf(`{"succeed":%t}`, succeed))
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("/orders/%d/payment", id), body)
	req.Header.Set("X-Dev-Customer-Id", "1")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec.Code
}

func checkPaymentOutcome(t *testing.T, pool *pgxpool.Pool, before domain.Order, succeed bool) {
	t.Helper()
	status, next := domain.PaymentFailed, domain.OrderPaymentFailed
	var transactions []domain.PaymentTransaction
	if succeed {
		status, next = domain.PaymentSucceeded, domain.OrderReadyForDelivery
		transactions = append(transactions, domain.PaymentTransaction{Type: domain.PaymentCapture, AmountCents: before.TotalCents})
	}
	payment, err := postgres.NewPayment(pool).PaymentByOrderID(t.Context(), before.ID)
	if err != nil {
		t.Fatal(err)
	}
	if payment.Status != status || payment.AmountCents != before.TotalCents || !slices.Equal(payment.Transactions, transactions) {
		t.Fatalf("unexpected payment: %+v", payment)
	}
	for _, target := range []domain.OrderStatus{domain.OrderAwaitingPayment, next} {
		if err := before.ChangeStatus(target, "1"); err != nil {
			t.Fatal(err)
		}
	}
	got, err := postgres.NewOrder(pool).OrderByID(t.Context(), before.ID)
	if err != nil || !reflect.DeepEqual(got, before) {
		t.Fatalf("got order %+v, %v; want %+v", got, err, before)
	}
}

func TestPostgresPaymentRollback(t *testing.T) {
	pool := testutil.NewTestPool(t)
	router := NewPostgresRouter(pool)
	order := confirmedOrder(t, pool)
	// Reject the final history entry after the capture and order update.
	_, err := pool.Exec(t.Context(), `ALTER TABLE order_status_history ADD CONSTRAINT reject_ready CHECK (to_status <> 'READY_FOR_DELIVERY')`)
	if err != nil {
		t.Fatal(err)
	}
	if code := postPayment(t.Context(), router, order.ID, true); code != http.StatusInternalServerError {
		t.Fatalf("payment returned HTTP %d", code)
	}
	var payments, transactions int
	err = pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM payments), (SELECT count(*) FROM payment_transactions)`).Scan(&payments, &transactions)
	if err != nil || payments != 0 || transactions != 0 {
		t.Fatalf("after rollback: payments=%d transactions=%d err=%v", payments, transactions, err)
	}
	got, err := postgres.NewOrder(pool).OrderByID(t.Context(), order.ID)
	if err != nil || !reflect.DeepEqual(got, order) {
		t.Fatalf("order after rollback: %+v, %v", got, err)
	}
	if _, err := pool.Exec(t.Context(), "ALTER TABLE order_status_history DROP CONSTRAINT reject_ready"); err != nil {
		t.Fatal(err)
	}
	if code := postPayment(t.Context(), router, order.ID, true); code != http.StatusCreated {
		t.Fatalf("retry returned HTTP %d", code)
	}
	checkPaymentOutcome(t, pool, order, true)
}

func TestPostgresPaymentConcurrent(t *testing.T) {
	for _, succeed := range []bool{true, false} {
		t.Run(fmt.Sprintf("succeed=%t", succeed), func(t *testing.T) {
			pool := testutil.NewTestPool(t)
			order := confirmedOrder(t, pool)
			routers := []http.Handler{NewPostgresRouter(pool), NewPostgresRouter(pool)}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			start := make(chan struct{})
			const attempts = 20
			results := make(chan int, attempts)
			for i := range attempts {
				go func() {
					<-start
					results <- postPayment(ctx, routers[i%2], order.ID, succeed)
				}()
			}
			close(start)
			created := 0
			for range attempts {
				switch code := <-results; code {
				case http.StatusCreated:
					created++
				case http.StatusConflict:
				default:
					t.Errorf("unexpected HTTP %d", code)
				}
			}
			if created != 1 {
				t.Fatalf("created %d payments, want 1", created)
			}
			checkPaymentOutcome(t, pool, order, succeed)
		})
	}
}

func TestPostgresDuplicatePaymentConflict(t *testing.T) {
	pool := testutil.NewTestPool(t)
	order := confirmedOrder(t, pool)
	// Simulate an existing payment whose order is still confirmed.
	_, err := postgres.NewPayment(pool).Create(t.Context(), domain.Payment{OrderID: order.ID, AmountCents: order.TotalCents, Status: domain.PaymentFailed})
	if err != nil {
		t.Fatal(err)
	}
	if code := postPayment(t.Context(), NewPostgresRouter(pool), order.ID, true); code != http.StatusConflict {
		t.Fatalf("duplicate payment returned HTTP %d", code)
	}
	got, err := postgres.NewOrder(pool).OrderByID(t.Context(), order.ID)
	if err != nil || !reflect.DeepEqual(got, order) {
		t.Fatalf("order after conflict: %+v, %v", got, err)
	}
}
