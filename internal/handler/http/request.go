package httphandler

import (
	"errors"
	"net/http"
	"strconv"

	"gogrocery/internal/domain"

	"github.com/gin-gonic/gin"
)

// Development identities stand in for authentication during local development.
const (
	devCustomerHeader = "X-Dev-Customer-Id"
	devEmployeeHeader = "X-Dev-Employee-Id"
	devOperatorHeader = "X-Dev-Operator-Id"
)

var errDevCustomerRequired = errors.New("development customer required")

func devCustomerID(c *gin.Context) (int64, error) {
	raw := c.GetHeader(devCustomerHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id != domain.DevCustomerID {
		return 0, errDevCustomerRequired
	}
	return id, nil
}

func requireDevCustomer(c *gin.Context) (int64, bool) {
	customerID, err := devCustomerID(c)
	if err != nil {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "development customer required")
		return 0, false
	}
	return customerID, true
}

func requireDevEmployee(c *gin.Context) (domain.DevEmployee, bool) {
	raw := c.GetHeader(devEmployeeHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	employee := domain.SampleDevEmployee()
	if err != nil || id != employee.ID {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "development employee required")
		return domain.DevEmployee{}, false
	}
	return employee, true
}

func requireDevOperator(c *gin.Context) (domain.DevOperator, bool) {
	raw := c.GetHeader(devOperatorHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	operator := domain.SampleDevOperator()
	if err != nil || id != operator.ID {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "development operator required")
		return domain.DevOperator{}, false
	}
	return operator, true
}

// allowDeliveryRead accepts the development operator or the development customer.
func allowDeliveryRead(c *gin.Context) bool {
	if devOperatorID(c) {
		return true
	}
	if _, err := devCustomerID(c); err == nil {
		return true
	}
	writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "development operator or customer required")
	return false
}

func devOperatorID(c *gin.Context) bool {
	raw := c.GetHeader(devOperatorHeader)
	if raw == "" {
		return false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return err == nil && id == domain.DevOperatorID
}

func pathID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		writeError(c, http.StatusBadRequest, errorCodeInvalidRequest, "invalid id")
		return 0, false
	}
	return id, true
}
