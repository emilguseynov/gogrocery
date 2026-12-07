package repository

import "gogrocery/internal/domain"

// SampleCatalog is process-local stage 1 data. Restarting the server clears it.
type SampleCatalog struct {
	Stores        []domain.Store
	Categories    []domain.Category
	Products      []domain.Product
	StoreProducts []domain.StoreProduct
	Stock         []domain.Stock
}

func NewSampleCatalog() SampleCatalog {
	return SampleCatalog{
		Stores: []domain.Store{
			{ID: 1, Name: "Downtown Market", Active: true},
			{ID: 2, Name: "Riverside Market", Active: true},
			{ID: 3, Name: "Closed Corner", Active: false},
		},
		Categories: []domain.Category{
			{ID: 1, Name: "Produce"},
			{ID: 2, Name: "Dairy"},
		},
		Products: []domain.Product{
			{ID: 1, Name: "Banana", CategoryID: 1, Unit: "kg"},
			{ID: 2, Name: "Milk", CategoryID: 2, Unit: "each"},
			{ID: 3, Name: "Eggs", CategoryID: 2, Unit: "each"},
		},
		StoreProducts: []domain.StoreProduct{
			{StoreID: 1, ProductID: 1, PriceCents: 129, Active: true},
			{StoreID: 2, ProductID: 1, PriceCents: 149, Active: true},
			{StoreID: 1, ProductID: 2, PriceCents: 399, Active: true},
			{StoreID: 2, ProductID: 2, PriceCents: 349, Active: true},
			{StoreID: 1, ProductID: 3, PriceCents: 499, Active: true},
			{StoreID: 3, ProductID: 2, PriceCents: 299, Active: true},
		},
		Stock: []domain.Stock{
			{StoreID: 1, ProductID: 1, Quantity: 40},
			{StoreID: 2, ProductID: 1, Quantity: 25},
			{StoreID: 1, ProductID: 2, Quantity: 12},
			{StoreID: 2, ProductID: 2, Quantity: 8},
			{StoreID: 1, ProductID: 3, Quantity: 0},
			{StoreID: 3, ProductID: 2, Quantity: 4},
		},
	}
}
