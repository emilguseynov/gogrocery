package repository

import (
	"context"
	"errors"
	"fmt"

	"gogrocery/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PaymentPostgres struct {
	pool *pgxpool.Pool
}

func NewPaymentPostgres(pool *pgxpool.Pool) *PaymentPostgres {
	return &PaymentPostgres{pool: pool}
}

func (r *PaymentPostgres) Create(payment domain.Payment) (domain.Payment, error) {
	ctx := context.Background()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Payment{}, fmt.Errorf("create payment: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
		INSERT INTO payments (order_id, amount_cents, status)
		VALUES ($1, $2, $3)
		RETURNING id;
	`
	err = tx.QueryRow(ctx, query,
		payment.OrderID,
		payment.AmountCents,
		string(payment.Status),
	).Scan(&payment.ID)
	if err != nil {
		return domain.Payment{}, fmt.Errorf("create payment: %w", err)
	}
	if err := insertPaymentTransactions(ctx, tx, payment); err != nil {
		return domain.Payment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Payment{}, fmt.Errorf("create payment: %w", err)
	}
	return payment, nil
}

func (r *PaymentPostgres) Save(payment domain.Payment) error {
	ctx := context.Background()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save payment %d: %w", payment.ID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
		UPDATE payments
		SET order_id = $2, status = $3, amount_cents = $4
		WHERE id = $1;
	`
	tag, err := tx.Exec(ctx, query, payment.ID, payment.OrderID, string(payment.Status), payment.AmountCents)
	if err != nil {
		return fmt.Errorf("save payment %d: %w", payment.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPaymentNotFound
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

func (r *PaymentPostgres) PaymentByOrderID(orderID int64) (domain.Payment, error) {
	ctx := context.Background()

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
		return domain.Payment{}, ErrPaymentNotFound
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
