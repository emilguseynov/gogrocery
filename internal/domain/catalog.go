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

type Product struct {
	ID         uint32
	Name       string
	CategoryID uint32
	Unit       string // for example "each" or "kg"
}

type StoreProduct struct {
	StoreID    uint32
	ProductID  uint32
	PriceCents int64
	Active     bool
}

type Stock struct {
	StoreID   uint32
	ProductID uint32
	Quantity  uint32
}
