package service

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/repository/memory"
)

func TestStartProcessing(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	orders := memory.NewOrder()
	svc := NewCart(memory.NewCart(), orders, &catalog)

	employee := domain.SampleDevEmployee()
	if employee.StoreID != 1 {
		t.Fatalf("sample employee store: got %d, want 1", employee.StoreID)
	}
	// Riverside Market. Store membership follows the employee value, not a fixed store.
	other := domain.DevEmployee{ID: employee.ID + 1, Name: "riverside", StoreID: 2}

	own := placeOrder(t, &svc, employee.StoreID)
	foreign := placeOrder(t, &svc, other.StoreID)

	if _, err := svc.StartProcessing(t.Context(), other, own.ID); !errors.Is(err, ErrOrderNotAtStore) {
		t.Fatalf("other employee, sample store: got %v", err)
	}
	if _, err := svc.StartProcessing(t.Context(), employee, foreign.ID); !errors.Is(err, ErrOrderNotAtStore) {
		t.Fatalf("sample employee, other store: got %v", err)
	}
	for _, id := range []int64{own.ID, foreign.ID} {
		stored, err := orders.OrderByID(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Status != domain.OrderPlaced || len(stored.StatusChanges) != 1 {
			t.Fatalf("rejected start changed order %d: %+v", id, stored)
		}
	}

	started, err := svc.StartProcessing(t.Context(), employee, own.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, started, employee)
	stored, err := orders.OrderByID(t.Context(), own.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, stored, employee)
	if stored.TotalCents != own.TotalCents || len(stored.Items) != 1 || stored.Items[0].PriceCents != own.Items[0].PriceCents {
		t.Fatalf("snapshot changed: %+v", stored)
	}

	if _, err := svc.StartProcessing(t.Context(), employee, own.ID); !errors.Is(err, domain.ErrStatusChangeNotAllowed) {
		t.Fatalf("start again: got %v", err)
	}
	stored, err = orders.OrderByID(t.Context(), own.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, stored, employee)

	started, err = svc.StartProcessing(t.Context(), other, foreign.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertStartedBy(t, started, other)

	completed, err := orders.Create(t.Context(), domain.Order{
		CustomerID: domain.DevCustomerID,
		StoreID:    employee.StoreID,
		Status:     domain.OrderDelivered,
		TotalCents: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartProcessing(t.Context(), employee, completed.ID); !errors.Is(err, domain.ErrStatusChangeNotAllowed) {
		t.Fatalf("delivered: got %v", err)
	}
	stored, err = orders.OrderByID(t.Context(), completed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != domain.OrderDelivered || len(stored.StatusChanges) != 0 {
		t.Fatalf("delivered was changed: %+v", stored)
	}

	if _, err := svc.StartProcessing(t.Context(), employee, 99); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("missing order: got %v", err)
	}
}

func placeOrder(t *testing.T, svc *Cart, storeID int64) domain.Order {
	t.Helper()
	cart, err := svc.Open(context.Background(), domain.DevCustomerID, storeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, cart.ID, 1, 2); err != nil {
		t.Fatal(err)
	}
	order, err := svc.Checkout(context.Background(), domain.DevCustomerID, cart.ID)
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != domain.OrderPlaced || order.StoreID != storeID || len(order.StatusChanges) != 1 {
		t.Fatalf("placed: %+v", order)
	}
	return order
}

func TestFulfillFromStock(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	orders := memory.NewOrder()
	svc := NewCart(memory.NewCart(), orders, &catalog)
	employee := domain.SampleDevEmployee()

	// Downtown Market is the sample employee's store.
	// Milk has stock; eggs are the product with none.
	const storeID int64 = 1
	const milkID int64 = 2
	const eggsID int64 = 3
	const requested int64 = 5
	const inStock int64 = 3

	milk := mustOffer(t, &catalog, storeID, milkID)
	if milk.Quantity <= inStock {
		t.Fatalf("milk offer: %+v", milk)
	}
	eggs := mustOffer(t, &catalog, storeID, eggsID)
	if eggs.Quantity != 0 {
		t.Fatalf("eggs offer: %+v", eggs)
	}

	// Fulfill every milk unit except three. The next order then asks for five.
	setupQty := milk.Quantity - inStock
	setup := startProcessing(t, &svc, employee, storeID, domain.CartItem{ProductID: milkID, Quantity: setupQty})
	setupPrice := orderItem(t, setup, milkID).PriceCents
	done, err := svc.Fulfill(context.Background(), employee, setup.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertConfirmed(t, done, employee)
	setupLine := orderItem(t, done, milkID)
	if setupLine.Quantity != setupQty || setupLine.FulfilledQuantity != setupQty || setupLine.PriceCents != setupPrice || setupLine.ProductID != milkID {
		t.Fatalf("full line: %+v", setupLine)
	}
	if done.TotalCents != setupQty*setupPrice {
		t.Fatalf("full total: got %d, want %d", done.TotalCents, setupQty*setupPrice)
	}
	if got := mustOffer(t, &catalog, storeID, milkID); got.Quantity != inStock {
		t.Fatalf("stock left: got %+v, want %d", got, inStock)
	}

	placed := checkOutItems(t, &svc, storeID,
		domain.CartItem{ProductID: milkID, Quantity: requested},
		domain.CartItem{ProductID: eggsID, Quantity: requested},
	)
	milkPlaced := orderItem(t, placed, milkID)
	eggsPlaced := orderItem(t, placed, eggsID)
	if milkPlaced.Quantity != requested || eggsPlaced.Quantity != requested || milkPlaced.PriceCents <= 0 || eggsPlaced.PriceCents <= 0 {
		t.Fatalf("placed lines: milk %+v eggs %+v", milkPlaced, eggsPlaced)
	}
	if _, err := svc.StartProcessing(t.Context(), employee, placed.ID); err != nil {
		t.Fatal(err)
	}

	partial, err := svc.Fulfill(context.Background(), employee, placed.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertConfirmed(t, partial, employee)
	if len(partial.Items) != 2 {
		t.Fatalf("items: %+v", partial.Items)
	}
	milkLine := orderItem(t, partial, milkID)
	eggsLine := orderItem(t, partial, eggsID)
	assertSameProduct(t, milkLine, milkPlaced)
	assertSameProduct(t, eggsLine, eggsPlaced)
	if milkLine.FulfilledQuantity != inStock {
		t.Fatalf("milk quantities: %+v", milkLine)
	}
	if eggsLine.FulfilledQuantity != 0 {
		t.Fatalf("eggs quantities: %+v", eggsLine)
	}
	wantTotal := inStock * milkPlaced.PriceCents
	if partial.TotalCents != wantTotal {
		t.Fatalf("total: got %d, want %d", partial.TotalCents, wantTotal)
	}
	if got := mustOffer(t, &catalog, storeID, milkID); got.Quantity != 0 {
		t.Fatalf("milk stock: got %+v", got)
	}
	if got := mustOffer(t, &catalog, storeID, eggsID); got.Quantity != 0 {
		t.Fatalf("eggs stock: got %+v", got)
	}

	stored, err := orders.OrderByID(t.Context(), partial.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertConfirmed(t, stored, employee)
	if stored.TotalCents != wantTotal || orderItem(t, stored, milkID).FulfilledQuantity != inStock {
		t.Fatalf("stored: %+v", stored)
	}

	// A second call may no-op or reject. It must not spend the three units again.
	_, _ = svc.Fulfill(context.Background(), employee, partial.ID)
	stored, err = orders.OrderByID(t.Context(), partial.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertConfirmed(t, stored, employee)
	milkLine = orderItem(t, stored, milkID)
	eggsLine = orderItem(t, stored, eggsID)
	assertSameProduct(t, milkLine, milkPlaced)
	assertSameProduct(t, eggsLine, eggsPlaced)
	if stored.TotalCents != wantTotal || milkLine.FulfilledQuantity != inStock {
		t.Fatalf("repeat milk: total %d line %+v", stored.TotalCents, milkLine)
	}
	if eggsLine.FulfilledQuantity != 0 {
		t.Fatalf("repeat eggs: %+v", eggsLine)
	}
	if got := mustOffer(t, &catalog, storeID, milkID); got.Quantity != 0 {
		t.Fatalf("repeat milk stock: got %+v", got)
	}
	if got := mustOffer(t, &catalog, storeID, eggsID); got.Quantity != 0 {
		t.Fatalf("repeat eggs stock: got %+v", got)
	}
}

func TestFulfillRejectedLeavesStock(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	orders := memory.NewOrder()
	svc := NewCart(memory.NewCart(), orders, &catalog)
	employee := domain.SampleDevEmployee()
	other := domain.DevEmployee{ID: employee.ID + 1, Name: "riverside", StoreID: 2}

	const storeID int64 = 1
	const milkID int64 = 2
	const requested int64 = 2

	milk := mustOffer(t, &catalog, storeID, milkID)
	if milk.Quantity <= requested {
		t.Fatalf("milk offer: %+v", milk)
	}
	started := startProcessing(t, &svc, employee, storeID, domain.CartItem{ProductID: milkID, Quantity: requested})
	placed := checkOutItems(t, &svc, storeID, domain.CartItem{ProductID: milkID, Quantity: requested})

	assertUnchanged := func(name string, want domain.Order) {
		t.Helper()
		if got := mustOffer(t, &catalog, storeID, milkID); got.Quantity != milk.Quantity {
			t.Fatalf("%s changed stock: got %+v, want %d", name, got, milk.Quantity)
		}
		got, err := orders.OrderByID(t.Context(), want.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != want.Status || got.TotalCents != want.TotalCents || len(got.StatusChanges) != len(want.StatusChanges) || len(got.Items) != len(want.Items) {
			t.Fatalf("%s changed the order: got %+v, want %+v", name, got, want)
		}
		for i := range want.Items {
			if got.Items[i] != want.Items[i] {
				t.Fatalf("%s changed item %d: got %+v, want %+v", name, i, got.Items[i], want.Items[i])
			}
		}
	}

	if _, err := svc.Fulfill(context.Background(), other, started.ID); !errors.Is(err, ErrOrderNotAtStore) {
		t.Fatalf("other store employee: got %v", err)
	}
	assertUnchanged("other store employee", started)

	if _, err := svc.Fulfill(context.Background(), employee, placed.ID); !errors.Is(err, domain.ErrStatusChangeNotAllowed) {
		t.Fatalf("placed order: got %v", err)
	}
	assertUnchanged("placed order", placed)
	assertUnchanged("placed order", started)

	if _, err := svc.Fulfill(context.Background(), employee, 99); !errors.Is(err, repository.ErrOrderNotFound) {
		t.Fatalf("missing order: got %v", err)
	}
	assertUnchanged("missing order", started)

	done, err := svc.Fulfill(context.Background(), employee, started.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertConfirmed(t, done, employee)
	if got := mustOffer(t, &catalog, storeID, milkID); got.Quantity != milk.Quantity-requested {
		t.Fatalf("stock after fulfill: got %+v, want %d", got, milk.Quantity-requested)
	}
}

func TestFulfillConcurrentStock(t *testing.T) {
	employee := domain.SampleDevEmployee()
	const storeID int64 = 1
	const milkID int64 = 2
	const rounds = 32

	for round := 0; round < rounds; round++ {
		catalog := NewCatalog(memory.NewSampleCatalog())
		orders := memory.NewOrder()
		svc := NewCart(memory.NewCart(), orders, &catalog)
		milk := mustOffer(t, &catalog, storeID, milkID)
		if milk.Quantity <= 0 {
			t.Fatalf("milk offer: %+v", milk)
		}
		initial := milk.Quantity
		first := startProcessing(t, &svc, employee, storeID, domain.CartItem{ProductID: milkID, Quantity: initial})
		second := startProcessing(t, &svc, employee, storeID, domain.CartItem{ProductID: milkID, Quantity: initial})
		price := orderItem(t, first, milkID).PriceCents

		// Both calls run together and can see the same stock.
		// The order that finds none left is rejected and stays unconfirmed.
		start := make(chan struct{})
		var wg sync.WaitGroup
		errc := make(chan error, 2)
		wg.Add(2)
		for _, id := range []int64{first.ID, second.ID} {
			go func(id int64) {
				defer wg.Done()
				<-start
				_, err := svc.Fulfill(context.Background(), employee, id)
				errc <- err
			}(id)
		}
		close(start)
		wg.Wait()
		close(errc)
		for err := range errc {
			if err != nil && !errors.Is(err, ErrNothingToFulfill) {
				t.Fatalf("round %d: %v", round, err)
			}
		}

		got := mustOffer(t, &catalog, storeID, milkID)
		if got.Quantity != 0 {
			t.Fatalf("round %d stock: got %+v", round, got)
		}
		var spent int64
		var confirmed int
		for _, id := range []int64{first.ID, second.ID} {
			order, err := orders.OrderByID(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			line := orderItem(t, order, milkID)
			if line.Quantity != initial || line.PriceCents != price || line.ProductID != milkID || line.Name != orderItem(t, first, milkID).Name {
				t.Fatalf("round %d snapshot: %+v", round, line)
			}
			if line.FulfilledQuantity < 0 || line.FulfilledQuantity > initial {
				t.Fatalf("round %d quantities: %+v", round, line)
			}
			if line.FulfilledQuantity == 0 {
				if order.Status != domain.OrderStoreProcessing || order.TotalCents != initial*price {
					t.Fatalf("round %d rejected order: %+v", round, order)
				}
				continue
			}
			assertConfirmed(t, order, employee)
			if len(order.Items) != 1 || order.TotalCents != line.FulfilledQuantity*price {
				t.Fatalf("round %d total: got %d line %+v", round, order.TotalCents, line)
			}
			confirmed++
			spent += line.FulfilledQuantity
		}
		if confirmed == 0 || spent != initial {
			t.Fatalf("round %d fulfilled %d from stock %d across %d orders", round, spent, initial, confirmed)
		}
	}
}

func TestFulfillRepeatUnderRace(t *testing.T) {
	employee := domain.SampleDevEmployee()
	const storeID int64 = 1
	const milkID int64 = 2
	const requested int64 = 5
	const rounds = 32

	for round := 0; round < rounds; round++ {
		catalog := NewCatalog(memory.NewSampleCatalog())
		orders := memory.NewOrder()
		svc := NewCart(memory.NewCart(), orders, &catalog)
		milk := mustOffer(t, &catalog, storeID, milkID)
		if milk.Quantity <= requested {
			t.Fatalf("milk offer: %+v", milk)
		}
		order := startProcessing(t, &svc, employee, storeID, domain.CartItem{ProductID: milkID, Quantity: requested})
		price := orderItem(t, order, milkID).PriceCents
		name := orderItem(t, order, milkID).Name

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		for i := 0; i < 2; i++ {
			go func() {
				defer wg.Done()
				<-start
				// The loser may no-op or reject. Neither call may deduct twice.
				_, _ = svc.Fulfill(context.Background(), employee, order.ID)
			}()
		}
		close(start)
		wg.Wait()

		stored, err := orders.OrderByID(t.Context(), order.ID)
		if err != nil {
			t.Fatal(err)
		}
		assertConfirmed(t, stored, employee)
		line := orderItem(t, stored, milkID)
		if line.ProductID != milkID || line.Name != name || line.Quantity != requested || line.PriceCents != price || line.FulfilledQuantity != requested {
			t.Fatalf("round %d line: %+v", round, line)
		}
		if len(stored.Items) != 1 || stored.TotalCents != requested*price {
			t.Fatalf("round %d total: got %d", round, stored.TotalCents)
		}
		if got := mustOffer(t, &catalog, storeID, milkID); got.Quantity != milk.Quantity-requested {
			t.Fatalf("round %d stock: got %+v, want %d", round, got, milk.Quantity-requested)
		}
	}
}

func TestFulfillNothingLeavesOrder(t *testing.T) {
	catalog := NewCatalog(memory.NewSampleCatalog())
	orders := memory.NewOrder()
	svc := NewCart(memory.NewCart(), orders, &catalog)
	employee := domain.SampleDevEmployee()

	const storeID int64 = 1
	const eggsID int64 = 3
	const requested int64 = 2

	eggs := mustOffer(t, &catalog, storeID, eggsID)
	if eggs.Quantity != 0 || eggs.PriceCents <= 0 {
		t.Fatalf("eggs offer: %+v", eggs)
	}
	started := startProcessing(t, &svc, employee, storeID, domain.CartItem{ProductID: eggsID, Quantity: requested})
	if started.TotalCents != requested*eggs.PriceCents {
		t.Fatalf("checkout total: got %d, want %d", started.TotalCents, requested*eggs.PriceCents)
	}

	if _, err := svc.Fulfill(context.Background(), employee, started.ID); !errors.Is(err, ErrNothingToFulfill) {
		t.Fatalf("eggs only: got %v", err)
	}
	stored, err := orders.OrderByID(t.Context(), started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != domain.OrderStoreProcessing || stored.TotalCents != started.TotalCents || len(stored.StatusChanges) != len(started.StatusChanges) {
		t.Fatalf("order changed: %+v", stored)
	}
	if len(stored.Items) != 1 || stored.Items[0].FulfilledQuantity != 0 || stored.Items[0].Quantity != requested {
		t.Fatalf("line changed: %+v", stored.Items)
	}
	if got := mustOffer(t, &catalog, storeID, eggsID); got.Quantity != 0 {
		t.Fatalf("stock changed: %+v", got)
	}
}

func startProcessing(t *testing.T, svc *Cart, employee domain.DevEmployee, storeID int64, items ...domain.CartItem) domain.Order {
	t.Helper()
	order := checkOutItems(t, svc, storeID, items...)
	started, err := svc.StartProcessing(t.Context(), employee, order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != domain.OrderStoreProcessing {
		t.Fatalf("processing: %+v", started)
	}
	return started
}

func checkOutItems(t *testing.T, svc *Cart, storeID int64, items ...domain.CartItem) domain.Order {
	t.Helper()
	cart, err := svc.Open(context.Background(), domain.DevCustomerID, storeID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if _, err := svc.AddItem(context.Background(), domain.DevCustomerID, cart.ID, item.ProductID, item.Quantity); err != nil {
			t.Fatal(err)
		}
	}
	order, err := svc.Checkout(context.Background(), domain.DevCustomerID, cart.ID)
	if err != nil {
		t.Fatal(err)
	}
	if order.Status != domain.OrderPlaced || order.StoreID != storeID || len(order.Items) != len(items) {
		t.Fatalf("placed: %+v", order)
	}
	return order
}

func orderItem(t *testing.T, order domain.Order, productID int64) domain.OrderItem {
	t.Helper()
	for _, item := range order.Items {
		if item.ProductID == productID {
			return item
		}
	}
	t.Fatalf("order %d missing product %d: %+v", order.ID, productID, order.Items)
	return domain.OrderItem{}
}

func assertSameProduct(t *testing.T, got, placed domain.OrderItem) {
	t.Helper()
	if got.ProductID != placed.ProductID || got.Name != placed.Name || got.Unit != placed.Unit || got.Quantity != placed.Quantity || got.PriceCents != placed.PriceCents {
		t.Fatalf("item snapshot: got %+v, placed %+v", got, placed)
	}
}

func assertConfirmed(t *testing.T, order domain.Order, employee domain.DevEmployee) {
	t.Helper()
	actor := strconv.FormatInt(employee.ID, 10)
	customer := strconv.FormatInt(domain.DevCustomerID, 10)
	if order.Status != domain.OrderConfirmed {
		t.Fatalf("status: got %s", order.Status)
	}
	if len(order.StatusChanges) != 3 {
		t.Fatalf("history: %+v", order.StatusChanges)
	}
	placed := order.StatusChanges[0]
	started := order.StatusChanges[1]
	confirmed := order.StatusChanges[2]
	if placed.To != domain.OrderPlaced || placed.Actor != customer {
		t.Fatalf("placed change: %+v", placed)
	}
	if started.From != domain.OrderPlaced || started.To != domain.OrderStoreProcessing || started.Actor != actor {
		t.Fatalf("processing change: %+v", started)
	}
	if confirmed.From != domain.OrderStoreProcessing || confirmed.To != domain.OrderConfirmed || confirmed.Actor != actor {
		t.Fatalf("confirmed change: %+v", confirmed)
	}
}

func assertStartedBy(t *testing.T, order domain.Order, employee domain.DevEmployee) {
	t.Helper()
	actor := strconv.FormatInt(employee.ID, 10)
	if order.Status != domain.OrderStoreProcessing || order.StoreID != employee.StoreID {
		t.Fatalf("started: %+v", order)
	}
	if len(order.StatusChanges) != 2 {
		t.Fatalf("history: %+v", order.StatusChanges)
	}
	if order.StatusChanges[0].To != domain.OrderPlaced || order.StatusChanges[0].Actor != strconv.FormatInt(domain.DevCustomerID, 10) {
		t.Fatalf("placed change: %+v", order.StatusChanges[0])
	}
	last := order.StatusChanges[1]
	if last.From != domain.OrderPlaced || last.To != domain.OrderStoreProcessing || last.Actor != actor {
		t.Fatalf("last change: %+v, want actor %s", last, actor)
	}
}
