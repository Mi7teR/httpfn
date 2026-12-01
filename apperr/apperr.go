// Package apperr describes errors that the HTTP layer turns into a status and an error_code.
//
// Services and repositories return *Error. The kind picks the HTTP status (response.StatusOf), Code
// and Message go to the client, Err (the cause) goes only to logs. The package knows nothing of HTTP.
package apperr

import "errors"

// Kind is the class of an error.
type Kind int

const (
	// KindInternal is a bug or an unexpected failure: 500.
	KindInternal Kind = iota
	// KindInvalid is a malformed request: 400.
	KindInvalid
	// KindUnauthorized is a missing or wrong credential: 401.
	KindUnauthorized
	// KindForbidden is a valid credential without access to the object: 403.
	KindForbidden
	// KindNotFound is a missing object: 404.
	KindNotFound
	// KindConflict is a state conflict, e.g. an order that already exists: 409.
	KindConflict
	// KindRejected is a valid request the business refused, e.g. an amount above the limit: 422.
	KindRejected
	// KindUpstream is a failed backend: 502.
	KindUpstream
	// KindTimeout is an operation that did not finish within the time the business gives it, e.g. an
	// order past its confirmation deadline: 504.
	KindTimeout
)

// CodeInternal is the code of any error that is not an *Error.
const CodeInternal = "internal_error"

// Error is an error with a kind, a stable code and a message for clients.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.Err }

// New returns an error without a cause.
func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// Wrap returns an error with a cause that is logged but never shown to clients.
func Wrap(kind Kind, code, message string, err error) *Error {
	return &Error{Kind: kind, Code: code, Message: message, Err: err}
}

// From returns the *Error inside err; any other error becomes KindInternal.
func From(err error) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	return Wrap(KindInternal, CodeInternal, "internal error", err)
}
