package domain

type Store struct {
	ID     int64
	Name   string
	Active bool
}

type Category struct {
	ID   int64
	Name string
}

type Unit string

const (
	UnitEach Unit = "each"
	UnitKG   Unit = "kg"
)

type Product struct {
	ID         int64
	Name       string
	CategoryID int64
	Unit       Unit
}

// StoreOffer is one product as sold by one store: its price and current quantity.
// Persistence will store the listing and the inventory quantity separately.
type StoreOffer struct {
	StoreID    int64
	ProductID  int64
	PriceCents int64
	Active     bool
	Quantity   int64
}
