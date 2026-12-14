package repository

import (
	"errors"
	"sync"

	"gogrocery/internal/domain"
)

var errPaymentExists = errors.New("payment already exists for this order")

// PaymentMemory is the process-local payment store.
type PaymentMemory struct {
	mu      sync.Mutex
	nextID  int64
	byOrder map[int64]domain.Payment
}

func NewPaymentMemory() *PaymentMemory {
	return &PaymentMemory{nextID: 1, byOrder: make(map[int64]domain.Payment)}
}

func (r *PaymentMemory) Create(payment domain.Payment) (domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.byOrder[payment.OrderID]; ok {
		return domain.Payment{}, errPaymentExists
	}
	payment.ID = r.nextID
	r.nextID++
	r.byOrder[payment.OrderID] = clonePayment(payment)
	return clonePayment(payment), nil
}

func (r *PaymentMemory) Save(payment domain.Payment) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	current, ok := r.byOrder[payment.OrderID]
	if !ok || current.ID != payment.ID {
		return ErrPaymentNotFound
	}
	r.byOrder[payment.OrderID] = clonePayment(payment)
	return nil
}

func (r *PaymentMemory) PaymentByOrderID(orderID int64) (domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	payment, ok := r.byOrder[orderID]
	if !ok {
		return domain.Payment{}, ErrPaymentNotFound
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
