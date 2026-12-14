package repository

import (
	"sync"

	"gogrocery/internal/domain"
)

// SampleCatalog is the in-memory catalog used in local development.
// Restarting the server clears it.
type SampleCatalog struct {
	mu         sync.Mutex
	stores     []domain.Store
	categories []domain.Category
	products   []domain.Product
	offers     []domain.StoreOffer
}

func NewSampleCatalog() *SampleCatalog {
	return &SampleCatalog{
		stores: []domain.Store{
			{ID: 1, Name: "Downtown Market", Active: true},
			{ID: 2, Name: "Riverside Market", Active: true},
			{ID: 3, Name: "Closed Corner", Active: false},
		},
		categories: []domain.Category{
			{ID: 1, Name: "Produce"},
			{ID: 2, Name: "Dairy"},
		},
		products: []domain.Product{
			{ID: 1, Name: "Banana", CategoryID: 1, Unit: "kg"},
			{ID: 2, Name: "Milk", CategoryID: 2, Unit: "each"},
			{ID: 3, Name: "Eggs", CategoryID: 2, Unit: "each"},
		},
		offers: []domain.StoreOffer{
			{StoreID: 1, ProductID: 1, PriceCents: 129, Active: true, Quantity: 40},
			{StoreID: 2, ProductID: 1, PriceCents: 149, Active: true, Quantity: 25},
			{StoreID: 1, ProductID: 2, PriceCents: 399, Active: true, Quantity: 12},
			{StoreID: 2, ProductID: 2, PriceCents: 349, Active: true, Quantity: 8},
			{StoreID: 1, ProductID: 3, PriceCents: 499, Active: true, Quantity: 0},
			{StoreID: 3, ProductID: 2, PriceCents: 299, Active: true, Quantity: 4},
		},
	}
}

func (c *SampleCatalog) Stores() []domain.Store {
	return c.stores
}

func (c *SampleCatalog) Store(id int64) (domain.Store, bool) {
	for _, store := range c.stores {
		if store.ID == id {
			return store, true
		}
	}
	return domain.Store{}, false
}

func (c *SampleCatalog) Product(id int64) (domain.Product, bool) {
	for _, product := range c.products {
		if product.ID == id {
			return product, true
		}
	}
	return domain.Product{}, false
}

func (c *SampleCatalog) Category(id int64) (domain.Category, bool) {
	for _, category := range c.categories {
		if category.ID == id {
			return category, true
		}
	}
	return domain.Category{}, false
}

func (c *SampleCatalog) OffersByStore(storeID int64) []domain.StoreOffer {
	c.mu.Lock()
	defer c.mu.Unlock()

	offers := make([]domain.StoreOffer, 0)
	for _, offer := range c.offers {
		if offer.StoreID == storeID {
			offers = append(offers, offer)
		}
	}
	return offers
}

// SetOfferQuantity sets the current stock for one store product.
// It returns false when that offer does not exist.
func (c *SampleCatalog) SetOfferQuantity(storeID, productID, quantity int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for i := range c.offers {
		if c.offers[i].StoreID == storeID && c.offers[i].ProductID == productID {
			c.offers[i].Quantity = quantity
			return true
		}
	}
	return false
}
