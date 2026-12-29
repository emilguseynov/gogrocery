package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

// Catalog stores catalog data in PostgreSQL.
type Catalog struct {
	pool catalogDB
}

type catalogDB interface {
	orderExec
	orderQuery
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var _ repository.CatalogRepository = (*Catalog)(nil)

// NewCatalog creates a catalog repository backed by pool.
func NewCatalog(pool *pgxpool.Pool) *Catalog {
	return &Catalog{pool: pool}
}

func (c *Catalog) Stores(ctx context.Context) ([]domain.Store, error) {
	query := `
		SELECT id, name, is_active
		FROM stores
		ORDER BY id;
	`
	rows, err := c.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list stores: %w", err)
	}
	defer rows.Close()

	stores := make([]domain.Store, 0)
	for rows.Next() {
		var store domain.Store

		err := rows.Scan(
			&store.ID,
			&store.Name,
			&store.Active,
		)
		if err != nil {
			return nil, fmt.Errorf("list stores: %w", err)
		}

		stores = append(stores, store)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list stores: %w", err)
	}

	return stores, nil
}

func (c *Catalog) Store(ctx context.Context, id int64) (domain.Store, bool, error) {
	query := `
		SELECT id, name, is_active
		FROM stores
		WHERE id = $1;
	`
	var store domain.Store
	err := c.pool.QueryRow(ctx, query, id).Scan(
		&store.ID,
		&store.Name,
		&store.Active,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Store{}, false, nil
	}
	if err != nil {
		return domain.Store{}, false, fmt.Errorf("store %d: %w", id, err)
	}
	return store, true, nil
}

func (c *Catalog) Product(ctx context.Context, id int64) (domain.Product, bool, error) {
	query := `
		SELECT id, name, category_id, measure_unit
		FROM products
		WHERE id = $1;
	`
	var product domain.Product
	err := c.pool.QueryRow(ctx, query, id).Scan(
		&product.ID,
		&product.Name,
		&product.CategoryID,
		&product.Unit,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Product{}, false, nil
	}
	if err != nil {
		return domain.Product{}, false, fmt.Errorf("product %d: %w", id, err)
	}
	return product, true, nil
}

func (c *Catalog) Category(ctx context.Context, id int64) (domain.Category, bool, error) {
	query := `
		SELECT id, name
		FROM categories
		WHERE id = $1;
	`
	var category domain.Category
	err := c.pool.QueryRow(ctx, query, id).Scan(
		&category.ID,
		&category.Name,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Category{}, false, nil
	}
	if err != nil {
		return domain.Category{}, false, fmt.Errorf("category %d: %w", id, err)
	}
	return category, true, nil
}

func (c *Catalog) OffersByStore(ctx context.Context, storeID int64) ([]domain.StoreOffer, error) {
	query := `
		SELECT sp.store_id, sp.product_id, sp.price_cents, sp.is_active, COALESCE(i.quantity, 0)
		FROM store_products sp
		LEFT JOIN inventory i 
			ON i.product_id = sp.product_id AND i.store_id = sp.store_id
		WHERE sp.store_id = $1
		ORDER BY sp.product_id;
	`
	rows, err := c.pool.Query(ctx, query, storeID)
	if err != nil {
		return nil, fmt.Errorf("offers for store %d: %w", storeID, err)
	}
	defer rows.Close()

	offers := make([]domain.StoreOffer, 0)
	for rows.Next() {
		var offer domain.StoreOffer
		err := rows.Scan(
			&offer.StoreID,
			&offer.ProductID,
			&offer.PriceCents,
			&offer.Active,
			&offer.Quantity,
		)
		if err != nil {
			return nil, fmt.Errorf("offers for store %d: %w", storeID, err)
		}
		offers = append(offers, offer)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("offers for store %d: %w", storeID, err)
	}
	return offers, nil
}

// SetOfferQuantity sets the current stock for one store product.
// It returns false when that offer does not exist.
func (c *Catalog) SetOfferQuantity(
	ctx context.Context,
	storeID, productID, quantity int64,
) (bool, error) {
	query := `
		UPDATE inventory 
		SET quantity = $3
		WHERE store_id = $1 AND product_id = $2;
	`
	tag, err := c.pool.Exec(ctx, query, storeID, productID, quantity)
	if err != nil {
		return false, fmt.Errorf("set offer quantity %d/%d: %w", storeID, productID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	return true, nil
}
