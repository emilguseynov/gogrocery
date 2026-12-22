package service

import (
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
	// mu covers pay and refund so two requests cannot capture one order twice.
	mu       sync.Mutex
	payments repository.PaymentRepository
	orders   repository.OrderRepository
}

func NewPayment(payments repository.PaymentRepository, orders repository.OrderRepository) Payment {
	return Payment{payments: payments, orders: orders}
}

// Pay charges the fulfilled total of the customer's confirmed order.
// Success stores one capture and moves the order through AWAITING_PAYMENT
// to READY_FOR_DELIVERY. Failure stores no capture and moves it to
// PAYMENT_FAILED. The actor is the customer id.
func (s *Payment) Pay(customerID, orderID int64, succeed bool) (domain.Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	order, err := s.orderForCustomer(customerID, orderID)
	if err != nil {
		return domain.Payment{}, err
	}
	expectedStatus := order.Status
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
	payment, err = s.payments.Create(payment)
	if err != nil {
		return domain.Payment{}, err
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
	if err := s.orders.Save(order, expectedStatus); err != nil {
		return domain.Payment{}, err
	}
	return payment, nil
}

// Get returns the payment for the customer's order.
// It does not change the order. A missing payment is repository.ErrPaymentNotFound.
func (s *Payment) Get(customerID, orderID int64) (domain.Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.orderForCustomer(customerID, orderID); err != nil {
		return domain.Payment{}, err
	}
	return s.payments.PaymentByOrderID(orderID)
}

// Refund records an accepted refund against the order's payment.
// It does not change the order. A refund of zero or less, or one above
// the amount still captured, is rejected and is not stored.
func (s *Payment) Refund(customerID, orderID, amountCents int64) (domain.Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.orderForCustomer(customerID, orderID); err != nil {
		return domain.Payment{}, err
	}
	payment, err := s.payments.PaymentByOrderID(orderID)
	if err != nil {
		return domain.Payment{}, err
	}
	if err := payment.Refund(amountCents); err != nil {
		return domain.Payment{}, err
	}
	if err := s.payments.Save(payment); err != nil {
		return domain.Payment{}, err
	}
	return payment, nil
}

func (s *Payment) orderForCustomer(customerID, orderID int64) (domain.Order, error) {
	order, err := s.orders.OrderByID(orderID)
	if err != nil {
		return domain.Order{}, err
	}
	if order.CustomerID != customerID {
		return domain.Order{}, ErrOrderNotOwned
	}
	return order, nil
}
