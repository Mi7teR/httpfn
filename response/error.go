package response

import (
	"net/http"

	"github.com/Mi7teR/endpoint/apperr"
)

// ErrorBody is the body of every error response.
type ErrorBody struct {
	ErrorCode    string       `json:"error_code"`
	ErrorMessage string       `json:"error_message"`
	Fields       []FieldError `json:"fields,omitempty"`
}

// FieldError names a request field that failed a validation rule.
type FieldError struct {
	Field string `json:"field"`
	Rule  string `json:"rule"`
}

// Error writes Err with the status of its apperr kind. The cause is never written.
type Error struct {
	Err error
}

func (r Error) WriteTo(w http.ResponseWriter, req *http.Request) error {
	e := apperr.From(r.Err)
	return JSON{
		Status: StatusOf(e.Kind),
		Data:   ErrorBody{ErrorCode: e.Code, ErrorMessage: e.Message},
	}.WriteTo(w, req)
}

// StatusOf maps an apperr kind to an HTTP status; an unknown kind is 500.
func StatusOf(kind apperr.Kind) int {
	switch kind {
	case apperr.KindInternal:
		return http.StatusInternalServerError
	case apperr.KindInvalid:
		return http.StatusBadRequest
	case apperr.KindUnauthorized:
		return http.StatusUnauthorized
	case apperr.KindForbidden:
		return http.StatusForbidden
	case apperr.KindNotFound:
		return http.StatusNotFound
	case apperr.KindConflict:
		return http.StatusConflict
	case apperr.KindRejected:
		return http.StatusUnprocessableEntity
	case apperr.KindUpstream:
		return http.StatusBadGateway
	case apperr.KindTimeout:
		return http.StatusGatewayTimeout
	}
	return http.StatusInternalServerError
}
