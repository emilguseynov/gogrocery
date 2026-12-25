package httphandler

import (
	"errors"
	"net/http"
	"strconv"

	"gogrocery/internal/domain"
)

// Development identities stand in for authentication during local development.
const (
	devCustomerHeader = "X-Dev-Customer-Id"
	devEmployeeHeader = "X-Dev-Employee-Id"
	devOperatorHeader = "X-Dev-Operator-Id"
)

var errDevCustomerRequired = errors.New("development customer required")

func devCustomerID(r *http.Request) (int64, error) {
	raw := r.Header.Get(devCustomerHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id != domain.DevCustomerID {
		return 0, errDevCustomerRequired
	}
	return id, nil
}

func requireDevCustomer(w http.ResponseWriter, r *http.Request) (int64, bool) {
	customerID, err := devCustomerID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "development customer required")
		return 0, false
	}
	return customerID, true
}

func requireDevEmployee(w http.ResponseWriter, r *http.Request) (domain.DevEmployee, bool) {
	raw := r.Header.Get(devEmployeeHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	employee := domain.SampleDevEmployee()
	if err != nil || id != employee.ID {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "development employee required")
		return domain.DevEmployee{}, false
	}
	return employee, true
}

func requireDevOperator(w http.ResponseWriter, r *http.Request) (domain.DevOperator, bool) {
	raw := r.Header.Get(devOperatorHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	operator := domain.SampleDevOperator()
	if err != nil || id != operator.ID {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "development operator required")
		return domain.DevOperator{}, false
	}
	return operator, true
}

// allowDeliveryRead accepts the development operator or the development customer.
func allowDeliveryRead(w http.ResponseWriter, r *http.Request) bool {
	if devOperatorID(r) {
		return true
	}
	if _, err := devCustomerID(r); err == nil {
		return true
	}
	writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "development operator or customer required")
	return false
}

func devOperatorID(r *http.Request) bool {
	raw := r.Header.Get(devOperatorHeader)
	if raw == "" {
		return false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && id == domain.DevOperatorID
}

func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, errorCodeInvalidRequest, "invalid id")
		return 0, false
	}
	return id, true
}
