package domain

type Store struct {
	ID     uint32
	Name   string
	Active bool
}

type Category struct {
	ID   uint32
	Name string
}

type Unit string

const (
	UnitEach Unit = "each"
	UnitKG   Unit = "kg"
)

type Product struct {
	ID         uint32
	Name       string
	CategoryID uint32
	Unit       Unit
}

// StoreOffer is one product as sold by one store: its price and current quantity.
// Persistence will store the listing and the inventory quantity separately.
type StoreOffer struct {
	StoreID    uint32
	ProductID  uint32
	PriceCents int64
	Active     bool
	Quantity   uint32
}
