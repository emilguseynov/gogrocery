// Package httphandler implements the grocery HTTP endpoints.
package httphandler

import (
	"encoding/json"
	"net/http"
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

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// writeError sends {"code":"...","message":"..."} and nothing else.
// message is a fixed phrase. Callers must not pass err.Error().
func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, httpError{Code: code, Message: message})
}
