package repository

import (
	"context"
	"errors"
	"fmt"

	"gogrocery/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

type CartPostgres struct {
	pool *pgxpool.Pool
}

func NewCartPostgres(pool *pgxpool.Pool) *CartPostgres {
	return &CartPostgres{pool: pool}
}

func (r *CartPostgres) Create(cart domain.Cart) (domain.Cart, error) {
	ctx := context.Background()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Cart{}, fmt.Errorf("create cart: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
-- to be implemented
`
	err = tx.QueryRow(ctx, query, cart.CustomerID, cart.StoreID).Scan(&cart.ID)
	if err != nil {
		return domain.Cart{}, fmt.Errorf("create cart: %w", err)
	}

	itemsQuery := `
-- to be implemented
`
	for _, item := range cart.Items {
		_, err := tx.Exec(ctx, itemsQuery, cart.ID, item.ProductID, item.Quantity)
		if err != nil {
			return domain.Cart{}, fmt.Errorf("create cart items: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Cart{}, fmt.Errorf("create cart: %w", err)
	}
	return cart, nil
}

func (r *CartPostgres) Save(cart domain.Cart) error {
	ctx := context.Background()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("save cart %d: %w", cart.ID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
-- to be implemented
`
	tag, err := tx.Exec(ctx, query, cart.ID)
	if err != nil {
		return fmt.Errorf("save cart %d: %w", cart.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrCartNotFound
	}

	deleteItemsQuery := `
-- to be implemented
`
	if _, err := tx.Exec(ctx, deleteItemsQuery, cart.ID); err != nil {
		return fmt.Errorf("save cart %d: %w", cart.ID, err)
	}

	itemsQuery := `
-- to be implemented
`
	for _, item := range cart.Items {
		_, err := tx.Exec(ctx, itemsQuery, cart.ID, item.ProductID, item.Quantity)
		if err != nil {
			return fmt.Errorf("save cart %d: %w", cart.ID, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("save cart %d: %w", cart.ID, err)
	}
	return nil
}

func (r *CartPostgres) CartByID(id int64) (domain.Cart, error) {
	query := `
-- to be implemented
`
	cart, err := scanCart(r.pool.Query(context.Background(), query, id))
	if errors.Is(err, ErrCartNotFound) {
		return domain.Cart{}, ErrCartNotFound
	}
	if err != nil {
		return domain.Cart{}, fmt.Errorf("cart %d: %w", id, err)
	}
	return cart, nil
}

func (r *CartPostgres) ActiveCartByCustomerAndStore(customerID, storeID int64) (domain.Cart, error) {
	query := `
-- to be implemented
`
	cart, err := scanCart(r.pool.Query(context.Background(), query, customerID, storeID))
	if errors.Is(err, ErrCartNotFound) {
		return domain.Cart{}, ErrCartNotFound
	}
	if err != nil {
		return domain.Cart{}, fmt.Errorf("active cart %d/%d: %w", customerID, storeID, err)
	}
	return cart, nil
}

func scanCart(rows pgxRows, err error) (domain.Cart, error) {
	if err != nil {
		return domain.Cart{}, err
	}
	defer rows.Close()

	var cart domain.Cart
	found := false
	for rows.Next() {
		var productID *int64
		var quantity *int64
		err := rows.Scan(&cart.ID, &cart.CustomerID, &cart.StoreID, &productID, &quantity)
		if err != nil {
			return domain.Cart{}, err
		}
		found = true
		if productID == nil {
			continue
		}
		itemQuantity := int64(0)
		if quantity != nil {
			itemQuantity = *quantity
		}
		cart.Items = append(cart.Items, domain.CartItem{
			ProductID: *productID,
			Quantity:  itemQuantity,
		})
	}
	if err := rows.Err(); err != nil {
		return domain.Cart{}, err
	}
	if !found {
		return domain.Cart{}, ErrCartNotFound
	}
	return cart, nil
}

// pgxRows is the subset of pgx.Rows these scans use.
type pgxRows interface {
	Close()
	Next() bool
	Scan(dest ...any) error
	Err() error
}
