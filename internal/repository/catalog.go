package repository

import "gogrocery/internal/domain"

// CatalogRepository reads catalog data and stores offer quantities.
// Business rules stay in the catalog service.
type CatalogRepository interface {
	Stores() []domain.Store
	Store(id int64) (domain.Store, bool)
	Product(id int64) (domain.Product, bool)
	Category(id int64) (domain.Category, bool)
	OffersByStore(storeID int64) []domain.StoreOffer
	// SetOfferQuantity sets the current stock for one store product.
	// It returns false when that offer does not exist.
	SetOfferQuantity(storeID, productID, quantity int64) bool
}
