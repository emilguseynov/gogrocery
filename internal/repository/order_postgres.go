package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"gogrocery/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrderPostgres struct {
	pool *pgxpool.Pool
}

func NewOrderPostgres(pool *pgxpool.Pool) *OrderPostgres {
	return &OrderPostgres{pool: pool}
}

func (r *OrderPostgres) Create(order domain.Order) (domain.Order, error) {
	ctx := context.Background()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, fmt.Errorf("create order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
-- to be implemented
`
	err = tx.QueryRow(ctx, query,
		order.CustomerID,
		order.StoreID,
		string(order.Status),
		order.TotalCents,
	).Scan(&order.ID)
	if err != nil {
		return domain.Order{}, fmt.Errorf("create order: %w", err)
	}

	if err := insertOrderItems(ctx, tx, order); err != nil {
		return domain.Order{}, err
	}
	if err := insertOrderHistory(ctx, tx, order); err != nil {
		return domain.Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, fmt.Errorf("create order: %w", err)
	}
	return order, nil
}

func (r *OrderPostgres) Save(order domain.Order) error {
	ctx := context.Background()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save order %d: %w", order.ID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
-- to be implemented
`
	tag, err := tx.Exec(ctx, query, order.ID, string(order.Status), order.TotalCents)
	if err != nil {
		return fmt.Errorf("save order %d: %w", order.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrOrderNotFound
	}

	deleteItemsQuery := `
-- to be implemented
`
	if _, err := tx.Exec(ctx, deleteItemsQuery, order.ID); err != nil {
		return fmt.Errorf("save order %d: %w", order.ID, err)
	}
	if err := insertOrderItems(ctx, tx, order); err != nil {
		return err
	}
	if err := insertOrderHistory(ctx, tx, order); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("save order %d: %w", order.ID, err)
	}
	return nil
}

func (r *OrderPostgres) OrderByID(id int64) (domain.Order, error) {
	ctx := context.Background()

	query := `
-- to be implemented
`
	var order domain.Order
	var status string
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&order.ID,
		&order.CustomerID,
		&order.StoreID,
		&status,
		&order.TotalCents,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, ErrOrderNotFound
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("order %d: %w", id, err)
	}
	order.Status = domain.OrderStatus(status)

	items, err := loadOrderItems(ctx, r.pool, id)
	if err != nil {
		return domain.Order{}, err
	}
	history, err := loadOrderHistory(ctx, r.pool, id)
	if err != nil {
		return domain.Order{}, err
	}
	order.Items = items
	order.StatusChanges = history
	return order, nil
}

type orderExec interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func insertOrderItems(ctx context.Context, tx orderExec, order domain.Order) error {
	itemsQuery := `
-- to be implemented
`
	for _, item := range order.Items {
		_, err := tx.Exec(ctx, itemsQuery,
			order.ID,
			item.ProductID,
			item.Name,
			string(item.Unit),
			item.Quantity,
			item.FulfilledQuantity,
			item.PriceCents,
		)
		if err != nil {
			return fmt.Errorf("save order %d items: %w", order.ID, err)
		}
	}
	return nil
}

func insertOrderHistory(ctx context.Context, tx orderExec, order domain.Order) error {
	historyQuery := `
-- to be implemented
`
	for _, change := range order.StatusChanges {
		actor, err := actorID(change.Actor)
		if err != nil {
			return fmt.Errorf("save order %d history: %w", order.ID, err)
		}
		_, err = tx.Exec(ctx, historyQuery,
			order.ID,
			fromStatusArg(change.From),
			string(change.To),
			actor,
		)
		if err != nil {
			return fmt.Errorf("save order %d history: %w", order.ID, err)
		}
	}
	return nil
}

type orderQuery interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadOrderItems(ctx context.Context, q orderQuery, orderID int64) ([]domain.OrderItem, error) {
	query := `
-- to be implemented
`
	rows, err := q.Query(ctx, query, orderID)
	if err != nil {
		return nil, fmt.Errorf("order %d items: %w", orderID, err)
	}
	defer rows.Close()

	items := make([]domain.OrderItem, 0)
	for rows.Next() {
		var item domain.OrderItem
		var unit string
		err := rows.Scan(
			&item.ProductID,
			&item.Name,
			&unit,
			&item.Quantity,
			&item.FulfilledQuantity,
			&item.PriceCents,
		)
		if err != nil {
			return nil, fmt.Errorf("order %d items: %w", orderID, err)
		}
		item.Unit = domain.Unit(unit)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("order %d items: %w", orderID, err)
	}
	return items, nil
}

func loadOrderHistory(ctx context.Context, q orderQuery, orderID int64) ([]domain.OrderStatusChange, error) {
	query := `
-- to be implemented
`
	rows, err := q.Query(ctx, query, orderID)
	if err != nil {
		return nil, fmt.Errorf("order %d history: %w", orderID, err)
	}
	defer rows.Close()

	changes := make([]domain.OrderStatusChange, 0)
	for rows.Next() {
		var from *string
		var to string
		var actor *int64
		err := rows.Scan(&from, &to, &actor)
		if err != nil {
			return nil, fmt.Errorf("order %d history: %w", orderID, err)
		}
		change := domain.OrderStatusChange{To: domain.OrderStatus(to)}
		if from != nil {
			change.From = domain.OrderStatus(*from)
		}
		if actor != nil {
			change.Actor = strconv.FormatInt(*actor, 10)
		}
		changes = append(changes, change)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("order %d history: %w", orderID, err)
	}
	return changes, nil
}

func fromStatusArg(status domain.OrderStatus) any {
	if status == "" {
		return nil
	}
	return string(status)
}

func actorID(actor string) (*int64, error) {
	if actor == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(actor, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("actor %q: %w", actor, err)
	}
	return &id, nil
}
