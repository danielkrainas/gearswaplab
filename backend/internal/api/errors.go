package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Error codes returned in the `code` field of an Error response. They are part
// of the contract: clients may branch on them, so treat renames as breaking.
const (
	CodeBadRequest          = "bad_request"
	CodeUnauthorized        = "unauthorized"
	CodeForbidden           = "forbidden"
	CodeNotFound            = "not_found"
	CodeConflict            = "conflict"
	CodeNotImplemented      = "not_implemented"
	CodeProviderUnavailable = "provider_unavailable"
	CodeInternal            = "internal_error"
)

// StatusError is an error that carries the HTTP status and machine-readable
// code to report. Handlers return it for conditions the OpenAPI document does
// not model as a typed response.
type StatusError struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
	Err     error
}

func (e *StatusError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *StatusError) Unwrap() error { return e.Err }

// Payload renders the error as the wire representation.
func (e *StatusError) Payload() Error {
	body := Error{Code: e.Code, Message: e.Message}
	if len(e.Details) > 0 {
		details := e.Details
		body.Details = &details
	}
	return body
}

// ErrNotImplemented is returned by handlers whose endpoint exists in the
// OpenAPI document but has no implementation yet.
var ErrNotImplemented = &StatusError{
	Status:  http.StatusNotImplemented,
	Code:    CodeNotImplemented,
	Message: "this endpoint is defined in the API contract but not implemented yet",
}

// Newf builds a StatusError with a formatted message.
func Newf(status int, code, format string, args ...any) *StatusError {
	return &StatusError{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

// NewUnauthorized builds a 401. (The bare names Unauthorized/Forbidden/NotFound
// belong to the generated response types.)
func NewUnauthorized(message string) *StatusError {
	return &StatusError{Status: http.StatusUnauthorized, Code: CodeUnauthorized, Message: message}
}

// NewForbidden builds a 403.
func NewForbidden(message string) *StatusError {
	return &StatusError{Status: http.StatusForbidden, Code: CodeForbidden, Message: message}
}

// NewNotFound builds a 404.
func NewNotFound(message string) *StatusError {
	return &StatusError{Status: http.StatusNotFound, Code: CodeNotFound, Message: message}
}

// WriteError writes err as a JSON Error body. Anything that is not a
// *StatusError is reported as an opaque 500 so internal detail does not leak;
// callers are expected to have logged the original.
func WriteError(w http.ResponseWriter, err error) {
	var se *StatusError
	if !errors.As(err, &se) {
		se = &StatusError{
			Status:  http.StatusInternalServerError,
			Code:    CodeInternal,
			Message: "an unexpected error occurred",
		}
	}
	WriteJSON(w, se.Status, se.Payload())
}

// WriteErrorf writes an ad-hoc JSON error with the given status and code.
func WriteErrorf(w http.ResponseWriter, status int, code, format string, args ...any) {
	WriteError(w, Newf(status, code, format, args...))
}

// WriteJSON writes v as a JSON response body.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// The header is already committed, so a marshal failure here can only be
	// logged by the caller's middleware; there is no way to change the status.
	_ = json.NewEncoder(w).Encode(v)
}
