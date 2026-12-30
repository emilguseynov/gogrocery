// Package httphandler implements the grocery HTTP endpoints.
package httphandler

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	errorCodeInvalidRequest        = "invalid_request"
	errorCodeNotFound              = "not_found"
	errorCodeCartEmpty             = "cart_empty"
	errorCodeInvalidStatusChange   = "invalid_status_change"
	errorCodeNothingToFulfill      = "nothing_to_fulfill"
	errorCodeRefundExceedsCaptured = "refund_exceeds_captured"
	errorCodeInternal              = "internal"
)

// errorMessageInternal is the only text a 500 response may carry.
const errorMessageInternal = "internal error"

// httpError is the only JSON shape an error response may have.
type httpError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(c *gin.Context, status int, code, message string) {
	c.JSON(status, httpError{Code: code, Message: message})
}

func writeTimeoutError(c *gin.Context, err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(c, http.StatusGatewayTimeout, "request_timeout", "request timed out")
		return true
	}

	return false
}
