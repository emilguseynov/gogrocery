package service

import (
	"errors"
	"strings"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

var ErrStoreNotFound = errors.New("store not found")

type Catalog struct {
	data *repository.SampleCatalog
}

func NewCatalog(data *repository.SampleCatalog) Catalog {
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
	for _, store := range s.data.Stores {
		if store.Active {
			activeStores = append(activeStores, store)
		}
	}
	return activeStores
}

func (s *Catalog) Store(id int64) (domain.Store, error) {
	for _, store := range s.data.Stores {
		if store.ID == id && store.Active {
			return store, nil
		}
	}
	return domain.Store{}, ErrStoreNotFound
}

func (s *Catalog) StoreProducts(storeID int64, name string) ([]StoreProduct, error) {
	if _, err := s.Store(storeID); err != nil {
		return nil, err
	}

	query := strings.ToLower(strings.TrimSpace(name))
	products := make([]StoreProduct, 0)
	for _, offer := range s.data.Offers {
		if offer.StoreID != storeID || !offer.Active {
			continue
		}
		product, ok := s.product(offer.ProductID)
		if !ok {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(product.Name), query) {
			continue
		}
		category, _ := s.category(product.CategoryID)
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

func (s *Catalog) product(id int64) (domain.Product, bool) {
	for _, product := range s.data.Products {
		if product.ID == id {
			return product, true
		}
	}
	return domain.Product{}, false
}

func (s *Catalog) category(id int64) (domain.Category, bool) {
	for _, category := range s.data.Categories {
		if category.ID == id {
			return category, true
		}
	}
	return domain.Category{}, false
}
