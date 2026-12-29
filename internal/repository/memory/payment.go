package memory

import (
	"context"
	"sync"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

// Payment is the process-local payment store.
type Payment struct {
	mu      sync.Mutex
	nextID  int64
	byOrder map[int64]domain.Payment
}

var _ repository.PaymentRepository = (*Payment)(nil)

// NewPayment creates an empty payment repository.
func NewPayment() *Payment {
	return &Payment{nextID: 1, byOrder: make(map[int64]domain.Payment)}
}

func (r *Payment) Create(ctx context.Context, payment domain.Payment) (domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Payment{}, err
	}

	if _, ok := r.byOrder[payment.OrderID]; ok {
		return domain.Payment{}, repository.ErrPaymentExists
	}
	payment.ID = r.nextID
	r.nextID++
	r.byOrder[payment.OrderID] = clonePayment(payment)
	return clonePayment(payment), nil
}

func (r *Payment) Save(ctx context.Context, payment domain.Payment) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	current, ok := r.byOrder[payment.OrderID]
	if !ok || current.ID != payment.ID {
		return repository.ErrPaymentNotFound
	}
	r.byOrder[payment.OrderID] = clonePayment(payment)
	return nil
}

func (r *Payment) PaymentByOrderID(ctx context.Context, orderID int64) (domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Payment{}, err
	}

	payment, ok := r.byOrder[orderID]
	if !ok {
		return domain.Payment{}, repository.ErrPaymentNotFound
	}
	return clonePayment(payment), nil
}

func clonePayment(payment domain.Payment) domain.Payment {
	if payment.Transactions == nil {
		return payment
	}
	txns := make([]domain.PaymentTransaction, len(payment.Transactions))
	copy(txns, payment.Transactions)
	payment.Transactions = txns
	return payment
}
