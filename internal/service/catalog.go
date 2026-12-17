package service

import (
	"context"
	"errors"
	"strings"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

var ErrStoreNotFound = errors.New("store not found")

type Catalog struct {
	data repository.CatalogRepository
}

func NewCatalog(data repository.CatalogRepository) Catalog {
	return Catalog{data: data}
}

// StoreProduct is one product as offered by a store, for customer browsing.
type StoreProduct struct {
	ID         int64
	Name       string
	Category   string
	Unit       domain.Unit
	PriceCents int64
	Available  bool
}

func (s *Catalog) ActiveStores(ctx context.Context) ([]domain.Store, error) {
	stores, err := s.data.Stores(ctx)
	if err != nil {
		return nil, err
	}
	activeStores := make([]domain.Store, 0)
	for _, store := range stores {
		if store.Active {
			activeStores = append(activeStores, store)
		}
	}
	return activeStores, nil
}

func (s *Catalog) Product(ctx context.Context, id int64) (domain.Product, bool, error) {
	return s.data.Product(ctx, id)
}

func (s *Catalog) Store(ctx context.Context, id int64) (domain.Store, error) {
	store, ok, err := s.data.Store(ctx, id)
	if err != nil {
		return domain.Store{}, err
	}
	if !ok || !store.Active {
		return domain.Store{}, ErrStoreNotFound
	}
	return store, nil
}

// Offer returns the active listing for one product in one store.
// The sequential scan is the Stage 1 lookup over the in-memory catalog.
// A later stage replaces it with a PostgreSQL read on the store-product index.
func (s *Catalog) Offer(ctx context.Context, storeID, productID int64) (domain.StoreOffer, bool, error) {
	offers, err := s.data.OffersByStore(ctx, storeID)
	if err != nil {
		return domain.StoreOffer{}, false, err
	}
	for _, offer := range offers {
		if offer.ProductID == productID && offer.Active {
			return offer, true, nil
		}
	}
	return domain.StoreOffer{}, false, nil
}

// Deduct removes quantity from one offer. The new stock is visible on Offer.
// It returns false when the offer is missing or the stock is short.
// A non-nil error means the catalog read or write failed, and stock is unchanged
// when the failure happens before the write.
func (s *Catalog) Deduct(ctx context.Context, storeID, productID, quantity int64) (bool, error) {
	if quantity <= 0 {
		return false, nil
	}
	offer, ok, err := s.Offer(ctx, storeID, productID)
	if err != nil {
		return false, err
	}
	if !ok || offer.Quantity < quantity {
		return false, nil
	}
	return s.data.SetOfferQuantity(ctx, storeID, productID, offer.Quantity-quantity)
}

func (s *Catalog) StoreProducts(ctx context.Context, storeID int64, name string) ([]StoreProduct, error) {
	if _, err := s.Store(ctx, storeID); err != nil {
		return nil, err
	}

	offers, err := s.data.OffersByStore(ctx, storeID)
	if err != nil {
		return nil, err
	}

	query := strings.ToLower(strings.TrimSpace(name))
	products := make([]StoreProduct, 0)
	for _, offer := range offers {
		if !offer.Active {
			continue
		}
		product, ok, err := s.data.Product(ctx, offer.ProductID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(product.Name), query) {
			continue
		}
		category, _, err := s.data.Category(ctx, product.CategoryID)
		if err != nil {
			return nil, err
		}
		products = append(products, StoreProduct{
			ID:         product.ID,
			Name:       product.Name,
			Category:   category.Name,
			Unit:       product.Unit,
			PriceCents: offer.PriceCents,
			Available:  offer.Quantity > 0,
		})
	}
	return products, nil
}
