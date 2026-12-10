package handler

import (
	"errors"
	"net/http"
	"strconv"

	"gogrocery/internal/domain"
)

// devCustomerHeader supplies the stage-1 customer id.
// It is a development-only mechanism and is not authentication.
const devCustomerHeader = "X-Dev-Customer-Id"

var errDevCustomerRequired = errors.New("development customer required")

func devCustomerID(r *http.Request) (int64, error) {
	raw := r.Header.Get(devCustomerHeader)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id != domain.DevCustomerID {
		return 0, errDevCustomerRequired
	}
	return id, nil
}
