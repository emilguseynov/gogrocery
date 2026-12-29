package service

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
)

var (
	ErrOrderNotConfirmed = errors.New("order is not confirmed")
	ErrOrderNotOwned     = errors.New("order does not belong to this customer")
)

// Payment is the simulated payment use case.
type Payment struct {
	transactional repository.TransactionalPaymentRepository
	// mu serializes in-memory payments and protects refund read-modify-write.
	mu       sync.Mutex
	payments repository.PaymentRepository
	orders   repository.OrderRepository
}

func NewPayment(payments repository.PaymentRepository, orders repository.OrderRepository) Payment {
	return Payment{payments: payments, orders: orders}
}

// NewTransactionalPayment uses database transactions for payment and order updates.
func NewTransactionalPayment(payments repository.TransactionalPaymentRepository, orders repository.OrderRepository) Payment {
	return Payment{payments: payments, orders: orders, transactional: payments}
}

// Pay charges the fulfilled total of the customer's confirmed order.
// Success stores one capture and moves the order through AWAITING_PAYMENT
// to READY_FOR_DELIVERY. Failure stores no capture and moves it to
// PAYMENT_FAILED. The actor is the customer id.
func (s *Payment) Pay(ctx context.Context, customerID, orderID int64, succeed bool) (domain.Payment, error) {
	if s.transactional != nil {
		return s.transactional.Pay(ctx, orderID, func(order *domain.Order) (domain.Payment, error) {
			return applyPayment(order, customerID, succeed)
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	order, err := s.orders.OrderByID(ctx, orderID)
	if err != nil {
		return domain.Payment{}, err
	}
	expectedStatus := order.Status
	payment, err := applyPayment(&order, customerID, succeed)
	if err != nil {
		return domain.Payment{}, err
	}
	payment, err = s.payments.Create(ctx, payment)
	if err != nil {
		return domain.Payment{}, err
	}
	// The in-memory payment already exists. Finish the matching order update.
	if err := s.orders.Save(context.WithoutCancel(ctx), order, expectedStatus); err != nil {
		return domain.Payment{}, err
	}
	return payment, nil
}

func applyPayment(order *domain.Order, customerID int64, succeed bool) (domain.Payment, error) {
	if order.CustomerID != customerID {
		return domain.Payment{}, ErrOrderNotOwned
	}
	if order.Status != domain.OrderConfirmed {
		return domain.Payment{}, ErrOrderNotConfirmed
	}

	payment := domain.Payment{
		OrderID:     order.ID,
		AmountCents: order.TotalCents,
		Status:      domain.PaymentFailed,
	}
	if succeed {
		payment.Status = domain.PaymentSucceeded
		payment.Capture(order.TotalCents)
	}

	actor := strconv.FormatInt(customerID, 10)
	if err := order.ChangeStatus(domain.OrderAwaitingPayment, actor); err != nil {
		return domain.Payment{}, err
	}
	next := domain.OrderPaymentFailed
	if succeed {
		next = domain.OrderReadyForDelivery
	}
	if err := order.ChangeStatus(next, actor); err != nil {
		return domain.Payment{}, err
	}
	return payment, nil
}

// Get returns the payment for the customer's order.
// It does not change the order. A missing payment is repository.ErrPaymentNotFound.
func (s *Payment) Get(ctx context.Context, customerID, orderID int64) (domain.Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.orderForCustomer(ctx, customerID, orderID); err != nil {
		return domain.Payment{}, err
	}
	return s.payments.PaymentByOrderID(ctx, orderID)
}

// Refund records an accepted refund against the order's payment.
// It does not change the order. A refund of zero or less, or one above
// the amount still captured, is rejected and is not stored.
func (s *Payment) Refund(ctx context.Context, customerID, orderID, amountCents int64) (domain.Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.orderForCustomer(ctx, customerID, orderID); err != nil {
		return domain.Payment{}, err
	}
	payment, err := s.payments.PaymentByOrderID(ctx, orderID)
	if err != nil {
		return domain.Payment{}, err
	}
	if err := payment.Refund(amountCents); err != nil {
		return domain.Payment{}, err
	}
	if err := s.payments.Save(ctx, payment); err != nil {
		return domain.Payment{}, err
	}
	return payment, nil
}

func (s *Payment) orderForCustomer(ctx context.Context, customerID, orderID int64) (domain.Order, error) {
	order, err := s.orders.OrderByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}
	if order.CustomerID != customerID {
		return domain.Order{}, ErrOrderNotOwned
	}
	return order, nil
}
