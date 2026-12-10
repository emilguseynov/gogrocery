package repository

import "gogrocery/internal/domain"

// CatalogRepository reads catalog data. Business rules stay in the catalog service.
type CatalogRepository interface {
	Stores() []domain.Store
	Store(id int64) (domain.Store, bool)
	Product(id int64) (domain.Product, bool)
	Category(id int64) (domain.Category, bool)
	OffersByStore(storeID int64) []domain.StoreOffer
}
