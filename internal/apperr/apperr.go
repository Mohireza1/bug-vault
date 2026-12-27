// Package apperr defines the single structured error type that crosses the
// Go -> UI boundary.
package apperr

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
)

// Kind classifies an error so the UI can react without parsing messages.
type Kind string

// Standard error kinds returned across the Go -> UI boundary.
const (
	KindInvalid  Kind = "invalid"
	KindNotFound Kind = "not_found"
	KindIO       Kind = "io"
	KindInternal Kind = "internal"
)

// Error is returned from service methods. Wails delivers the error text to the
// UI, so Error() returns JSON ({"kind","message"}) that the frontend parses
// back into a typed AppError (see frontend/src/lib/ipc).
type Error struct {
	Kind    Kind   `json:"kind"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	b, err := json.Marshal(e)
	if err != nil {
		return `{"kind":"internal","message":"failed to encode error"}`
	}
	return string(b)
}

// New creates an Error of the given kind.
func New(kind Kind, message string) *Error {
	return &Error{Kind: kind, Message: message}
}

// IsCanceled reports whether err represents a user- or context-initiated cancellation.
func IsCanceled(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cancelled by user") || strings.Contains(msg, "canceled by user")
}

// Wrap converts any error into an *Error. Existing *Error values pass through
// unchanged; common stdlib errors are classified with user-friendly kinds.
func Wrap(err error) *Error {
	if err == nil {
		return nil
	}
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return New(KindIO, "The operation timed out. Please try again.")
	case errors.Is(err, os.ErrNotExist):
		return New(KindNotFound, err.Error())
	case errors.Is(err, os.ErrPermission):
		return New(KindIO, "Permission denied: "+err.Error())
	default:
		return New(KindInternal, err.Error())
	}
}
