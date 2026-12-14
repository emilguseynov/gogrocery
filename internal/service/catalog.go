package service

import (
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

func (s *Catalog) ActiveStores() []domain.Store {
	activeStores := make([]domain.Store, 0)
	for _, store := range s.data.Stores() {
		if store.Active {
			activeStores = append(activeStores, store)
		}
	}
	return activeStores
}

func (s *Catalog) Product(id int64) (domain.Product, bool) {
	return s.data.Product(id)
}

func (s *Catalog) Store(id int64) (domain.Store, error) {
	store, ok := s.data.Store(id)
	if !ok || !store.Active {
		return domain.Store{}, ErrStoreNotFound
	}
	return store, nil
}

// Offer returns the active listing for one product in one store.
// The sequential scan is the Stage 1 lookup over the in-memory catalog.
// A later stage replaces it with a PostgreSQL read on the store-product index.
func (s *Catalog) Offer(storeID, productID int64) (domain.StoreOffer, bool) {
	for _, offer := range s.data.OffersByStore(storeID) {
		if offer.ProductID == productID && offer.Active {
			return offer, true
		}
	}
	return domain.StoreOffer{}, false
}

// Deduct removes quantity from one offer. The new stock is visible on Offer.
// It returns false when the offer is missing or the stock is short.
func (s *Catalog) Deduct(storeID, productID, quantity int64) bool {
	if quantity <= 0 {
		return false
	}
	offer, ok := s.Offer(storeID, productID)
	if !ok || offer.Quantity < quantity {
		return false
	}
	return s.data.SetOfferQuantity(storeID, productID, offer.Quantity-quantity)
}

func (s *Catalog) StoreProducts(storeID int64, name string) ([]StoreProduct, error) {
	if _, err := s.Store(storeID); err != nil {
		return nil, err
	}

	query := strings.ToLower(strings.TrimSpace(name))
	products := make([]StoreProduct, 0)
	for _, offer := range s.data.OffersByStore(storeID) {
		if !offer.Active {
			continue
		}
		product, ok := s.data.Product(offer.ProductID)
		if !ok {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(product.Name), query) {
			continue
		}
		category, _ := s.data.Category(product.CategoryID)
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
