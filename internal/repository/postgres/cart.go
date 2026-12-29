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

// Cart stores cart data in PostgreSQL.
type Cart struct {
	pool *pgxpool.Pool
}

var _ repository.CartRepository = (*Cart)(nil)

// NewCart creates a cart repository backed by pool.
func NewCart(pool *pgxpool.Pool) *Cart {
	return &Cart{pool: pool}
}

func (r *Cart) Create(ctx context.Context, cart domain.Cart) (domain.Cart, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Cart{}, fmt.Errorf("create cart: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Insert the cart and return its generated ID.
	query := `
		INSERT INTO carts (customer_id, store_id)
		VALUES ($1, $2)
		ON CONFLICT (customer_id, store_id) DO NOTHING
		RETURNING id;
	`
	err = tx.QueryRow(ctx, query, cart.CustomerID, cart.StoreID).Scan(&cart.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Cart{}, repository.ErrCartExists
	}
	if err != nil {
		return domain.Cart{}, fmt.Errorf("create cart: %w", err)
	}

	// Insert one product and quantity for the new cart.
	itemsQuery := `
		INSERT INTO cart_items (cart_id, product_id, quantity)
		VALUES ($1, $2, $3);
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

// AddItem increments the stored quantity so concurrent additions accumulate.
func (r *Cart) AddItem(ctx context.Context, cartID, productID, quantity int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("add item to cart: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := performLockQuery(ctx, tx, cartID); err != nil {
		return err
	}

	const query = `
		INSERT INTO cart_items (cart_id, product_id, quantity)
		VALUES ($1, $2, $3)
		ON CONFLICT (cart_id, product_id)
		DO UPDATE SET quantity = cart_items.quantity + $3;
	`
	_, err = tx.Exec(ctx, query, cartID, productID, quantity)
	if err != nil {
		return fmt.Errorf("add product %d to cart %d: %w", productID, cartID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("add item to cart: %w", err)
	}

	return nil
}

func (r *Cart) SetQuantity(ctx context.Context, cartID, productID, quantity int64) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := performLockQuery(ctx, tx, cartID); err != nil {
			return err
		}
		const query = `
			UPDATE cart_items
			SET quantity = $3
			WHERE cart_id = $1 AND product_id = $2;
		`
		tag, err := tx.Exec(ctx, query, cartID, productID, quantity)
		if err != nil {
			return fmt.Errorf("set quantity for product %d in cart %d: %w", productID, cartID, err)
		}
		if tag.RowsAffected() == 0 {
			return repository.ErrCartItemNotFound
		}
		return nil
	})
}

func (r *Cart) RemoveItem(ctx context.Context, cartID, productID int64) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := performLockQuery(ctx, tx, cartID); err != nil {
			return err
		}
		const query = `
			DELETE FROM cart_items
			WHERE cart_id = $1 AND product_id = $2;
		`
		tag, err := tx.Exec(ctx, query, cartID, productID)
		if err != nil {
			return fmt.Errorf("remove product %d from cart %d: %w", productID, cartID, err)
		}
		if tag.RowsAffected() == 0 {
			return repository.ErrCartItemNotFound
		}
		return nil
	})
}

func (r *Cart) ClearCart(ctx context.Context, cartID int64) error {
	const query = `
		DELETE FROM cart_items
		WHERE cart_id = $1;
	`
	if _, err := r.pool.Exec(ctx, query, cartID); err != nil {
		return fmt.Errorf("clear cart %d: %w", cartID, err)
	}
	return nil
}

const selectCart = `
		SELECT c.id, c.customer_id, c.store_id, i.product_id, i.quantity
		FROM carts c
		LEFT JOIN cart_items i ON i.cart_id = c.id
`

func (r *Cart) CartByID(ctx context.Context, id int64) (domain.Cart, error) {
	// Load the cart and its items by ID, including carts with no items.
	const query = selectCart + `
		WHERE c.id = $1
		ORDER BY i.product_id;
	`
	cart, err := scanCart(r.pool.Query(ctx, query, id))
	if errors.Is(err, repository.ErrCartNotFound) {
		return domain.Cart{}, repository.ErrCartNotFound
	}
	if err != nil {
		return domain.Cart{}, fmt.Errorf("cart %d: %w", id, err)
	}
	return cart, nil
}

func (r *Cart) ActiveCartByCustomerAndStore(ctx context.Context, customerID, storeID int64) (domain.Cart, error) {
	// Load the customer's cart for the store and its items, including an empty cart.
	const query = selectCart + `
		WHERE c.customer_id = $1 AND c.store_id = $2
		ORDER BY i.product_id;
	`
	cart, err := scanCart(r.pool.Query(ctx, query, customerID, storeID))
	if errors.Is(err, repository.ErrCartNotFound) {
		return domain.Cart{}, repository.ErrCartNotFound
	}
	if err != nil {
		return domain.Cart{}, fmt.Errorf("active cart %d/%d: %w", customerID, storeID, err)
	}
	return cart, nil
}

func (r *Cart) Checkout(
	ctx context.Context,
	cartID int64,
	build func(domain.Cart, repository.CatalogRepository) (domain.Order, error),
) (domain.Order, error) {
	var order domain.Order
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := performLockQuery(ctx, tx, cartID); err != nil {
			return err
		}

		const query = selectCart + `
			WHERE c.id = $1
			ORDER BY i.product_id;
		`
		cart, err := scanCart(tx.Query(ctx, query, cartID))
		if errors.Is(err, repository.ErrCartNotFound) {
			return repository.ErrCartNotFound
		}
		if err != nil {
			return fmt.Errorf("checkout %d: %w", cartID, err)
		}

		order, err = build(cart, &Catalog{pool: tx})
		if err != nil {
			return err
		}
		order, err = createOrder(ctx, tx, order)
		if err != nil {
			return err
		}

		if _, err = tx.Exec(ctx, "DELETE FROM cart_items WHERE cart_id = $1", cartID); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return domain.Order{}, err
	}

	return order, nil
}

// performLockQuery locks the cart until the caller commits or rolls back tx.
func performLockQuery(ctx context.Context, tx pgx.Tx, cartID int64) error {
	const query = `
		SELECT id
		FROM carts
		WHERE id = $1
		FOR UPDATE;`
	var lockedID int64
	err := tx.QueryRow(ctx, query, cartID).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.ErrCartNotFound
	}
	if err != nil {
		return fmt.Errorf("lock cart %d: %w", cartID, err)
	}
	return nil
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
		return domain.Cart{}, repository.ErrCartNotFound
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
