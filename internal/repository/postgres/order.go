package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

// Order stores order data in PostgreSQL.
type Order struct {
	pool *pgxpool.Pool
}

var _ repository.FulfillmentRepository = (*Order)(nil)

// NewOrder creates a order repository backed by pool.
func NewOrder(pool *pgxpool.Pool) *Order {
	return &Order{pool: pool}
}

func (r *Order) Create(ctx context.Context, order domain.Order) (domain.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, fmt.Errorf("create order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	order, err = createOrder(ctx, tx, order)
	if err != nil {
		return domain.Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, fmt.Errorf("create order: %w", err)
	}
	return order, nil
}

func createOrder(ctx context.Context, tx pgx.Tx, order domain.Order) (domain.Order, error) {
	query := `
		INSERT INTO orders (customer_id, store_id, status, total_cents)
		VALUES ($1, $2, $3, $4)
		RETURNING id;
	`
	err := tx.QueryRow(
		ctx, query,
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
	return order, nil
}

func (r *Order) Save(ctx context.Context, order domain.Order, expectedStatus domain.OrderStatus) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save order %d: %w", order.ID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := saveOrder(ctx, tx, order, expectedStatus); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("save order %d: %w", order.ID, err)
	}
	return nil
}

func saveOrder(
	ctx context.Context,
	tx pgx.Tx,
	order domain.Order,
	expectedStatus domain.OrderStatus,
) error {
	query := `
		UPDATE orders
		SET status = $2, total_cents = $3
		WHERE id = $1 AND status = $4;
	`
	tag, err := tx.Exec(
		ctx,
		query,
		order.ID,
		string(order.Status),
		order.TotalCents,
		string(expectedStatus),
	)
	if err != nil {
		return fmt.Errorf("save order %d: %w", order.ID, err)
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		const checkOrder = "SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)"
		if err := tx.QueryRow(ctx, checkOrder, order.ID).Scan(&exists); err != nil {
			return fmt.Errorf("check order %d: %w", order.ID, err)
		}
		if !exists {
			return repository.ErrOrderNotFound
		}
		return repository.ErrOrderConflict
	}

	// Checkout snapshots are immutable. Only fulfillment changes item quantities.
	if expectedStatus == domain.OrderStoreProcessing && order.Status == domain.OrderConfirmed {
		for _, item := range order.Items {
			tag, err := tx.Exec(ctx, `UPDATE order_items SET fulfilled_quantity = $3
				WHERE order_id = $1 AND product_id = $2`, order.ID, item.ProductID, item.FulfilledQuantity)
			if err != nil {
				return fmt.Errorf("fulfill order %d item %d: %w", order.ID, item.ProductID, err)
			}
			if tag.RowsAffected() != 1 {
				return repository.ErrOrderConflict
			}
		}
	}
	if err := insertOrderHistory(ctx, tx, order); err != nil {
		return err
	}
	return nil
}

func (r *Order) OrderByID(ctx context.Context, id int64) (domain.Order, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return domain.Order{}, fmt.Errorf("order by id: %d: %w", id, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	return loadOrder(ctx, tx, id, false)
}

// Fulfill holds the order and inventory locks until pgx commits or rolls back.
func (r *Order) Fulfill(
	ctx context.Context,
	id int64,
	apply func(domain.Order, repository.InventoryRepository) (domain.Order, error),
) (domain.Order, error) {
	var result domain.Order
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		order, err := loadOrder(ctx, tx, id, true)
		if err != nil {
			return err
		}
		result, err = apply(order, inventory{ctx: ctx, tx: tx})
		if err != nil {
			return err
		}
		return saveOrder(ctx, tx, result, domain.OrderStoreProcessing)
	})
	if err != nil {
		return domain.Order{}, err
	}
	return result, nil
}

func loadOrder(ctx context.Context, tx pgx.Tx, id int64, lock bool) (domain.Order, error) {
	query := `
		SELECT id, customer_id, store_id, status, total_cents
		FROM orders
		WHERE id = $1`
	if lock {
		query += " FOR UPDATE"
	}
	var order domain.Order
	var status string
	err := tx.QueryRow(ctx, query, id).Scan(
		&order.ID,
		&order.CustomerID,
		&order.StoreID,
		&status,
		&order.TotalCents,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, repository.ErrOrderNotFound
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("order %d: %w", id, err)
	}
	order.Status = domain.OrderStatus(status)

	items, err := loadOrderItems(ctx, tx, id)
	if err != nil {
		return domain.Order{}, err
	}
	history, err := loadOrderHistory(ctx, tx, id)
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
		INSERT INTO order_items (order_id, product_id, name, measure_unit, quantity, fulfilled_quantity, price_cents)
		VALUES ($1, $2, $3, $4, $5, $6, $7);
	`
	for _, item := range order.Items {
		_, err := tx.Exec(
			ctx, itemsQuery,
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
		INSERT INTO order_status_history (
			order_id,
			from_status,
			to_status,
			actor_id
		)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (order_id, to_status) DO NOTHING;
	`
	for _, change := range order.StatusChanges {
		actor, err := actorID(change.Actor)
		if err != nil {
			return fmt.Errorf("save order %d history: %w", order.ID, err)
		}
		_, err = tx.Exec(
			ctx, historyQuery,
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

func loadOrderItems(ctx context.Context, tx pgx.Tx, orderID int64) ([]domain.OrderItem, error) {
	query := `
		SELECT product_id, name, measure_unit, quantity, fulfilled_quantity, price_cents
		FROM order_items
		WHERE order_id = $1
		ORDER BY product_id;
	`
	rows, err := tx.Query(ctx, query, orderID)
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

func loadOrderHistory(
	ctx context.Context,
	tx pgx.Tx,
	orderID int64,
) ([]domain.OrderStatusChange, error) {
	query := `
		SELECT from_status, to_status, actor_id
		FROM order_status_history
		WHERE order_id = $1
		ORDER BY id;
	`
	rows, err := tx.Query(ctx, query, orderID)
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
