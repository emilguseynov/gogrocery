package postgres

import (
	"context"
	"errors"
	"fmt"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Payment stores payment data in PostgreSQL.
type Payment struct {
	pool *pgxpool.Pool
}

var _ repository.TransactionalPaymentRepository = (*Payment)(nil)

// NewPayment creates a payment repository backed by pool.
func NewPayment(pool *pgxpool.Pool) *Payment {
	return &Payment{pool: pool}
}

func (r *Payment) Create(ctx context.Context, payment domain.Payment) (domain.Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Payment{}, fmt.Errorf("create payment: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	payment, err = createPayment(ctx, tx, payment)
	if err != nil {
		return domain.Payment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Payment{}, fmt.Errorf("create payment: %w", err)
	}
	return payment, nil
}

// Pay serializes attempts for the same order across API instances.
func (r *Payment) Pay(
	ctx context.Context,
	orderID int64,
	apply func(*domain.Order) (domain.Payment, error),
) (domain.Payment, error) {
	var result domain.Payment
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		order, err := loadOrder(ctx, tx, orderID, true)
		if err != nil {
			return err
		}
		expectedStatus := order.Status
		payment, err := apply(&order)
		if err != nil {
			return err
		}
		result, err = createPayment(ctx, tx, payment)
		if err != nil {
			return err
		}
		return saveOrder(ctx, tx, order, expectedStatus)
	})
	if err != nil {
		return domain.Payment{}, err
	}
	return result, nil
}

func createPayment(ctx context.Context, tx pgx.Tx, payment domain.Payment) (domain.Payment, error) {
	query := `
		INSERT INTO payments (order_id, amount_cents, status)
		VALUES ($1, $2, $3)
		ON CONFLICT (order_id) DO NOTHING
		RETURNING id;
	`
	err := tx.QueryRow(ctx, query,
		payment.OrderID,
		payment.AmountCents,
		string(payment.Status),
	).Scan(&payment.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Payment{}, repository.ErrPaymentExists
	}
	if err != nil {
		return domain.Payment{}, fmt.Errorf("create payment: %w", err)
	}
	if err := insertPaymentTransactions(ctx, tx, payment); err != nil {
		return domain.Payment{}, err
	}
	return payment, nil
}

func (r *Payment) Save(ctx context.Context, payment domain.Payment) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save payment %d: %w", payment.ID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
		UPDATE payments
		SET status = $3, amount_cents = $4
		WHERE id = $1 AND order_id = $2;
	`
	tag, err := tx.Exec(ctx, query, payment.ID, payment.OrderID, string(payment.Status), payment.AmountCents)
	if err != nil {
		return fmt.Errorf("save payment %d: %w", payment.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return repository.ErrPaymentNotFound
	}

	deleteTransactionsQuery := `
		DELETE FROM payment_transactions
		WHERE payment_id = $1;
	`
	if _, err := tx.Exec(ctx, deleteTransactionsQuery, payment.ID); err != nil {
		return fmt.Errorf("save payment %d: %w", payment.ID, err)
	}
	if err := insertPaymentTransactions(ctx, tx, payment); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("save payment %d: %w", payment.ID, err)
	}
	return nil
}

func (r *Payment) PaymentByOrderID(ctx context.Context, orderID int64) (domain.Payment, error) {
	query := `
		SELECT id, order_id, amount_cents, status
		FROM payments
		WHERE order_id = $1;
	`
	var payment domain.Payment
	var status string
	err := r.pool.QueryRow(ctx, query, orderID).Scan(
		&payment.ID,
		&payment.OrderID,
		&payment.AmountCents,
		&status,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Payment{}, repository.ErrPaymentNotFound
	}
	if err != nil {
		return domain.Payment{}, fmt.Errorf("payment for order %d: %w", orderID, err)
	}
	payment.Status = domain.PaymentStatus(status)

	transactions, err := loadPaymentTransactions(ctx, r.pool, payment.ID)
	if err != nil {
		return domain.Payment{}, err
	}
	payment.Transactions = transactions
	return payment, nil
}

func insertPaymentTransactions(ctx context.Context, tx orderExec, payment domain.Payment) error {
	transactionsQuery := `
		INSERT INTO payment_transactions (payment_id, type, amount_cents)
		VALUES ($1, $2, $3);
	`
	for _, txn := range payment.Transactions {
		_, err := tx.Exec(ctx, transactionsQuery, payment.ID, string(txn.Type), txn.AmountCents)
		if err != nil {
			return fmt.Errorf("save payment %d transactions: %w", payment.ID, err)
		}
	}
	return nil
}

func loadPaymentTransactions(ctx context.Context, q orderQuery, paymentID int64) ([]domain.PaymentTransaction, error) {
	query := `
		SELECT type, amount_cents
		FROM payment_transactions
		WHERE payment_id = $1
		ORDER BY id;
	`
	rows, err := q.Query(ctx, query, paymentID)
	if err != nil {
		return nil, fmt.Errorf("payment %d transactions: %w", paymentID, err)
	}
	defer rows.Close()

	transactions := make([]domain.PaymentTransaction, 0)
	for rows.Next() {
		var txn domain.PaymentTransaction
		var kind string
		err := rows.Scan(&kind, &txn.AmountCents)
		if err != nil {
			return nil, fmt.Errorf("payment %d transactions: %w", paymentID, err)
		}
		txn.Type = domain.PaymentTransactionType(kind)
		transactions = append(transactions, txn)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("payment %d transactions: %w", paymentID, err)
	}
	return transactions, nil
}
