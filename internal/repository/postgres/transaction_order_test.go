package postgres

import (
	"context"
	"errors"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Only query methods are provided. Beginning or ending a transaction would panic.
type borrowedTx struct {
	pgx.Tx
	t   *testing.T
	ctx context.Context
}

func (tx borrowedTx) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	if ctx != tx.ctx {
		tx.t.Fatal("query lost the transaction context")
	}
	return missingOrderRow{}
}

type missingOrderRow struct{}

func (missingOrderRow) Scan(...any) error { return pgx.ErrNoRows }

func (tx borrowedTx) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	if ctx != tx.ctx {
		tx.t.Fatal("write lost the transaction context")
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestOrdersBorrowTransaction(t *testing.T) {
	ctx := t.Context()
	tx := borrowedTx{t: t, ctx: ctx}
	if _, err := loadOrder(ctx, tx, 1, true); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("OrderByID returned %v, want ErrOrderNotFound", err)
	}
	if _, err := createOrder(ctx, tx, domain.Order{}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Create returned %v, want the query error", err)
	}
	if err := saveOrder(ctx, tx, domain.Order{ID: 1}, domain.OrderPlaced); err != nil {
		t.Fatal(err)
	}
}
