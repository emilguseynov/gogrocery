package repository

import (
	"context"

	"gogrocery/internal/domain"
)

// CatalogRepository reads catalog data and stores offer quantities.
// Business rules stay in the catalog service.
// A missing record is false with a nil error.
// A non-nil error means the read or write failed.
type CatalogRepository interface {
	Stores(ctx context.Context) ([]domain.Store, error)
	Store(ctx context.Context, id int64) (domain.Store, bool, error)
	Product(ctx context.Context, id int64) (domain.Product, bool, error)
	Category(ctx context.Context, id int64) (domain.Category, bool, error)
	OffersByStore(ctx context.Context, storeID int64) ([]domain.StoreOffer, error)
	// SetOfferQuantity sets the current stock for one store product.
	// It returns false when that offer does not exist.
	SetOfferQuantity(ctx context.Context, storeID, productID, quantity int64) (bool, error)
}
