package service

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

var (
	ErrInvalidQuantity   = errors.New("quantity must be positive")
	ErrProductNotInStore = errors.New("product is not sold by this store")
	ErrEmptyCart         = errors.New("cart is empty")
)

// CartNotOwnedError means the cart exists but belongs to another customer.
type CartNotOwnedError struct {
	CartID     int64
	CustomerID int64
}

func (e CartNotOwnedError) Error() string {
	return "cart does not belong to this customer"
}

// CartItemNotFoundError means the cart has no line for this product.
type CartItemNotFoundError struct {
	CartID    int64
	ProductID int64
}

func (e CartItemNotFoundError) Error() string {
	return "no item with this product id"
}

// CartLine is one cart item with the store's current catalog price.
type CartLine struct {
	ProductID  int64
	Name       string
	Unit       domain.Unit
	Quantity   int64
	PriceCents int64
	Available  bool
}

// CartView is a cart with current catalog prices and a calculated total.
type CartView struct {
	ID         int64
	CustomerID int64
	StoreID    int64
	Items      []CartLine
	TotalCents int64
}

// Cart handles carts, checkout, and store fulfillment.
type Cart struct {
	// Only in-memory fulfillment needs process-local serialization.
	fulfillment repository.FulfillmentRepository
	mu          sync.Mutex
	carts       repository.CartRepository
	orders      repository.OrderRepository
	checkout    repository.CheckoutRepository
	catalog     *Catalog
}

func NewCart(
	carts repository.CartRepository,
	orders repository.OrderRepository,
	catalog *Catalog,
) Cart {
	return Cart{carts: carts, orders: orders, catalog: catalog}
}

// NewTransactionalCart uses database transactions for checkout and fulfillment.
func NewTransactionalCart(
	carts repository.CheckoutRepository,
	orders repository.FulfillmentRepository,
	catalog *Catalog,
) Cart {
	return Cart{carts: carts, checkout: carts, orders: orders, catalog: catalog, fulfillment: orders}
}

// Active returns the customer's open cart for the store.
// It returns an error when that cart does not exist.
func (s *Cart) Active(ctx context.Context, customerID, storeID int64) (domain.Cart, error) {
	return s.carts.ActiveCartByCustomerAndStore(ctx, customerID, storeID)
}

// Open returns the customer's active cart for the store.
// It creates an empty cart when none exists. Checkout keeps the cart
// and only clears its lines, so a later open returns that same cart.
func (s *Cart) Open(ctx context.Context, customerID, storeID int64) (domain.Cart, error) {
	if _, err := s.catalog.Store(ctx, storeID); err != nil {
		return domain.Cart{}, err
	}

	cart, err := s.Active(ctx, customerID, storeID)
	if err == nil {
		return cart, nil
	}
	if !errors.Is(err, repository.ErrCartNotFound) {
		return domain.Cart{}, err
	}

	cart, err = s.carts.Create(ctx, domain.Cart{
		CustomerID: customerID,
		StoreID:    storeID,
	})
	// Another request may have opened this cart since the lookup.
	if errors.Is(err, repository.ErrCartExists) {
		return s.Active(ctx, customerID, storeID)
	}
	return cart, err
}

// Get returns one cart when it belongs to the customer.
func (s *Cart) Get(ctx context.Context, customerID, cartID int64) (domain.Cart, error) {
	cart, err := s.carts.CartByID(ctx, cartID)
	if err != nil {
		return domain.Cart{}, err
	}
	if cart.CustomerID != customerID {
		return domain.Cart{}, CartNotOwnedError{CartID: cartID, CustomerID: customerID}
	}

	return cart, nil
}

// View returns the customer's cart with current catalog prices and a total.
func (s *Cart) View(ctx context.Context, customerID, cartID int64) (CartView, error) {
	cart, err := s.Get(ctx, customerID, cartID)
	if err != nil {
		return CartView{}, err
	}
	lines, total, err := priceLines(ctx, cart, s.catalog)
	if err != nil {
		return CartView{}, err
	}
	return CartView{
		ID:         cart.ID,
		CustomerID: cart.CustomerID,
		StoreID:    cart.StoreID,
		Items:      lines,
		TotalCents: total,
	}, nil
}

// priceLines reads every cart line against the current catalog.
// View and checkout both use it, so a line is priced in one place.
func priceLines(ctx context.Context, cart domain.Cart, catalog *Catalog) ([]CartLine, int64, error) {
	lines := make([]CartLine, 0, len(cart.Items))
	var total int64
	for _, item := range cart.Items {
		offer, ok, err := catalog.Offer(ctx, cart.StoreID, item.ProductID)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			return nil, 0, ErrProductNotInStore
		}
		product, ok, err := catalog.Product(ctx, item.ProductID)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			return nil, 0, ErrProductNotInStore
		}
		lines = append(lines, CartLine{
			ProductID:  item.ProductID,
			Name:       product.Name,
			Unit:       product.Unit,
			Quantity:   item.Quantity,
			PriceCents: offer.PriceCents,
			Available:  offer.Quantity > 0,
		})
		total += offer.PriceCents * item.Quantity
	}
	return lines, total, nil
}

// AddItem adds a product to the customer's cart.
func (s *Cart) AddItem(
	ctx context.Context,
	customerID, cartID, productID, quantity int64,
) (domain.Cart, error) {
	if err := positiveQuantity(quantity); err != nil {
		return domain.Cart{}, err
	}
	cart, err := s.Get(ctx, customerID, cartID)
	if err != nil {
		return domain.Cart{}, err
	}
	_, ok, err := s.catalog.Offer(ctx, cart.StoreID, productID)
	if err != nil {
		return domain.Cart{}, err
	}
	if !ok {
		return domain.Cart{}, ErrProductNotInStore
	}

	if err := s.carts.AddItem(ctx, cartID, productID, quantity); err != nil {
		return domain.Cart{}, err
	}
	return s.carts.CartByID(ctx, cartID)
}

// SetQuantity changes how many units of a product are in the cart.
func (s *Cart) SetQuantity(ctx context.Context, customerID, cartID, productID, quantity int64) (domain.Cart, error) {
	if err := positiveQuantity(quantity); err != nil {
		return domain.Cart{}, err
	}
	if _, err := s.Get(ctx, customerID, cartID); err != nil {
		return domain.Cart{}, err
	}
	err := s.carts.SetQuantity(ctx, cartID, productID, quantity)
	if errors.Is(err, repository.ErrCartItemNotFound) {
		return domain.Cart{}, CartItemNotFoundError{CartID: cartID, ProductID: productID}
	}
	if err != nil {
		return domain.Cart{}, err
	}
	return s.carts.CartByID(ctx, cartID)
}

// RemoveItem removes a product from the cart.
func (s *Cart) RemoveItem(ctx context.Context, customerID, cartID, productID int64) (domain.Cart, error) {
	if _, err := s.Get(ctx, customerID, cartID); err != nil {
		return domain.Cart{}, err
	}
	err := s.carts.RemoveItem(ctx, cartID, productID)
	if errors.Is(err, repository.ErrCartItemNotFound) {
		return domain.Cart{}, CartItemNotFoundError{CartID: cartID, ProductID: productID}
	}
	if err != nil {
		return domain.Cart{}, err
	}
	return s.carts.CartByID(ctx, cartID)
}

// Checkout turns the customer's cart into an order.
// Prices and product details are copied from the catalog at this moment.
// The cart stays, with its lines cleared, so the same cart can be filled again.
func (s *Cart) Checkout(ctx context.Context, customerID, cartID int64) (domain.Order, error) {
	if s.checkout != nil {
		return s.checkout.Checkout(ctx, cartID, func(cart domain.Cart, repo repository.CatalogRepository) (domain.Order, error) {
			if cart.CustomerID != customerID {
				return domain.Order{}, CartNotOwnedError{CartID: cartID, CustomerID: customerID}
			}
			catalog := NewCatalog(repo)
			return orderFromCart(ctx, cart, &catalog)
		})
	}

	cart, err := s.Get(ctx, customerID, cartID)
	if err != nil {
		return domain.Order{}, err
	}

	order, err := orderFromCart(ctx, cart, s.catalog)
	if err != nil {
		return domain.Order{}, err
	}
	order, err = s.orders.Create(ctx, order)
	if err != nil {
		return domain.Order{}, err
	}
	// The in-memory order already exists. Finish clearing its cart even on cancellation.
	if err := s.carts.ClearCart(context.WithoutCancel(ctx), cartID); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

// orderFromCart copies priced lines into an order snapshot.
func orderFromCart(ctx context.Context, cart domain.Cart, catalog *Catalog) (domain.Order, error) {
	if len(cart.Items) == 0 {
		return domain.Order{}, ErrEmptyCart
	}
	if _, err := catalog.Store(ctx, cart.StoreID); err != nil {
		return domain.Order{}, err
	}

	lines, total, err := priceLines(ctx, cart, catalog)
	if err != nil {
		return domain.Order{}, err
	}
	items := make([]domain.OrderItem, len(lines))
	for i, line := range lines {
		items[i] = domain.OrderItem{
			ProductID:  line.ProductID,
			Name:       line.Name,
			Unit:       line.Unit,
			Quantity:   line.Quantity,
			PriceCents: line.PriceCents,
		}
	}
	order := domain.Order{
		CustomerID: cart.CustomerID,
		StoreID:    cart.StoreID,
		Items:      items,
		TotalCents: total,
	}
	// The first status is recorded through ChangeStatus so checkout stores
	// one history row, from empty to PLACED, attributed to the customer.
	if err := order.ChangeStatus(domain.OrderPlaced, strconv.FormatInt(cart.CustomerID, 10)); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

func positiveQuantity(quantity int64) error {
	if quantity <= 0 {
		return ErrInvalidQuantity
	}
	return nil
}
