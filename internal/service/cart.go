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
	ErrOrderNotAtStore   = errors.New("order is not at this store")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrNothingToFulfill  = errors.New("nothing to fulfill")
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

// Cart is the cart and checkout use cases.
type Cart struct {
	// mu covers fulfillment so two requests cannot spend the same stock.
	mu      sync.Mutex
	carts   repository.CartRepository
	orders  repository.OrderRepository
	catalog *Catalog
}

func NewCart(carts repository.CartRepository, orders repository.OrderRepository, catalog *Catalog) Cart {
	return Cart{carts: carts, orders: orders, catalog: catalog}
}

// Active returns the customer's open cart for the store.
// It returns an error when that cart does not exist.
func (s *Cart) Active(customerID, storeID int64) (domain.Cart, error) {
	return s.carts.ActiveCartByCustomerAndStore(customerID, storeID)
}

// Open returns the customer's active cart for the store.
// It creates an empty cart when none exists. Checkout keeps the cart
// and only clears its lines, so a later open returns that same cart.
func (s *Cart) Open(ctx context.Context, customerID, storeID int64) (domain.Cart, error) {
	if _, err := s.catalog.Store(ctx, storeID); err != nil {
		return domain.Cart{}, err
	}

	cart, err := s.Active(customerID, storeID)
	if err == nil {
		return cart, nil
	}
	if !errors.Is(err, repository.ErrCartNotFound) {
		return domain.Cart{}, err
	}

	return s.carts.Create(domain.Cart{
		CustomerID: customerID,
		StoreID:    storeID,
	})
}

// Get returns one cart when it belongs to the customer.
func (s *Cart) Get(customerID, cartID int64) (domain.Cart, error) {
	cart, err := s.carts.CartByID(cartID)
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
	cart, err := s.Get(customerID, cartID)
	if err != nil {
		return CartView{}, err
	}
	lines, total, err := s.priceLines(ctx, cart)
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
func (s *Cart) priceLines(ctx context.Context, cart domain.Cart) ([]CartLine, int64, error) {
	lines := make([]CartLine, 0, len(cart.Items))
	var total int64
	for _, item := range cart.Items {
		offer, ok, err := s.catalog.Offer(ctx, cart.StoreID, item.ProductID)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			return nil, 0, ErrProductNotInStore
		}
		product, ok, err := s.catalog.Product(ctx, item.ProductID)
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
func (s *Cart) AddItem(ctx context.Context, customerID, cartID, productID, quantity int64) (domain.Cart, error) {
	if err := positiveQuantity(quantity); err != nil {
		return domain.Cart{}, err
	}
	cart, err := s.Get(customerID, cartID)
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

	if i, ok := lineAt(cart.Items, productID); ok {
		cart.Items[i].Quantity += quantity
	} else {
		cart.Items = append(cart.Items, domain.CartItem{
			ProductID: productID,
			Quantity:  quantity,
		})
	}
	return s.save(cart)
}

// SetQuantity changes how many units of a product are in the cart.
func (s *Cart) SetQuantity(customerID, cartID, productID, quantity int64) (domain.Cart, error) {
	if err := positiveQuantity(quantity); err != nil {
		return domain.Cart{}, err
	}
	cart, err := s.Get(customerID, cartID)
	if err != nil {
		return domain.Cart{}, err
	}
	i, ok := lineAt(cart.Items, productID)
	if !ok {
		return domain.Cart{}, lineNotFound(cart.ID, productID)
	}
	cart.Items[i].Quantity = quantity
	return s.save(cart)
}

// RemoveItem removes a product from the cart.
func (s *Cart) RemoveItem(customerID, cartID, productID int64) (domain.Cart, error) {
	cart, err := s.Get(customerID, cartID)
	if err != nil {
		return domain.Cart{}, err
	}
	i, ok := lineAt(cart.Items, productID)
	if !ok {
		return domain.Cart{}, lineNotFound(cart.ID, productID)
	}
	cart.Items = append(cart.Items[:i], cart.Items[i+1:]...)
	return s.save(cart)
}

// Checkout turns the customer's cart into an order.
// Prices and product details are copied from the catalog at this moment.
// The cart stays, with its lines cleared, so the same cart can be filled again.
func (s *Cart) Checkout(ctx context.Context, customerID, cartID int64) (domain.Order, error) {
	cart, err := s.Get(customerID, cartID)
	if err != nil {
		return domain.Order{}, err
	}

	order, err := s.orderFromCart(ctx, cart)
	if err != nil {
		return domain.Order{}, err
	}
	order, err = s.orders.Create(order)
	if err != nil {
		return domain.Order{}, err
	}
	cart.Items = nil
	if _, err := s.save(cart); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

// orderFromCart copies priced lines into an order snapshot.
func (s *Cart) orderFromCart(ctx context.Context, cart domain.Cart) (domain.Order, error) {
	if len(cart.Items) == 0 {
		return domain.Order{}, ErrEmptyCart
	}
	if _, err := s.catalog.Store(ctx, cart.StoreID); err != nil {
		return domain.Order{}, err
	}

	lines, total, err := s.priceLines(ctx, cart)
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

// StartProcessing moves a PLACED order at the employee's store to STORE_PROCESSING.
// The employee id is recorded as the actor. A different store and any later status
// are rejected without writing the order.
func (s *Cart) StartProcessing(employee domain.DevEmployee, orderID int64) (domain.Order, error) {
	order, err := s.orders.OrderByID(orderID)
	if err != nil {
		return domain.Order{}, err
	}
	if order.StoreID != employee.StoreID {
		return domain.Order{}, ErrOrderNotAtStore
	}
	actor := strconv.FormatInt(employee.ID, 10)
	if err := order.ChangeStatus(domain.OrderStoreProcessing, actor); err != nil {
		return domain.Order{}, err
	}
	if err := s.orders.Save(order); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

// Fulfill fills each requested line up to the stock on hand and deducts that
// stock once. The total becomes fulfilled quantity times the copied price.
// A STORE_PROCESSING order moves to CONFIRMED with the employee id as the actor.
// When that total would be zero, the order and the stock stay as they are.
// A later call does not deduct again.
func (s *Cart) Fulfill(ctx context.Context, employee domain.DevEmployee, orderID int64) (domain.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	order, err := s.orders.OrderByID(orderID)
	if err != nil {
		return domain.Order{}, err
	}
	if order.StoreID != employee.StoreID {
		return domain.Order{}, ErrOrderNotAtStore
	}
	if order.Status != domain.OrderStoreProcessing {
		return domain.Order{}, domain.ErrStatusChangeNotAllowed
	}

	items := make([]domain.OrderItem, len(order.Items))
	copy(items, order.Items)
	planned := make([]int64, len(items))
	var total int64
	for i := range items {
		planned[i], err = availableFulfillment(ctx, s.catalog, order.StoreID, items[i].ProductID, items[i].Quantity)
		if err != nil {
			return domain.Order{}, err
		}
		total += planned[i] * items[i].PriceCents
	}
	if total <= 0 {
		return domain.Order{}, ErrNothingToFulfill
	}
	for i := range items {
		if planned[i] == 0 {
			continue
		}
		ok, err := s.catalog.Deduct(ctx, order.StoreID, items[i].ProductID, planned[i])
		if err != nil {
			return domain.Order{}, err
		}
		if !ok {
			return domain.Order{}, ErrInsufficientStock
		}
		items[i].FulfilledQuantity = planned[i]
	}
	order.Items = items
	order.TotalCents = total
	if err := order.ChangeStatus(domain.OrderConfirmed, strconv.FormatInt(employee.ID, 10)); err != nil {
		return domain.Order{}, err
	}
	if err := s.orders.Save(order); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

// availableFulfillment is how many requested units current stock can supply.
func availableFulfillment(ctx context.Context, catalog *Catalog, storeID, productID, requested int64) (int64, error) {
	if requested <= 0 {
		return 0, nil
	}
	offer, ok, err := catalog.Offer(ctx, storeID, productID)
	if err != nil {
		return 0, err
	}
	if !ok || offer.Quantity <= 0 {
		return 0, nil
	}
	if requested < offer.Quantity {
		return requested, nil
	}
	return offer.Quantity, nil
}

func (s *Cart) save(cart domain.Cart) (domain.Cart, error) {
	if err := s.carts.Save(cart); err != nil {
		return domain.Cart{}, err
	}
	return cart, nil
}

func positiveQuantity(quantity int64) error {
	if quantity <= 0 {
		return ErrInvalidQuantity
	}
	return nil
}

func lineAt(items []domain.CartItem, productID int64) (int, bool) {
	for i := range items {
		if items[i].ProductID == productID {
			return i, true
		}
	}
	return 0, false
}

func lineNotFound(cartID, productID int64) error {
	return CartItemNotFoundError{CartID: cartID, ProductID: productID}
}
