package response

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-playground/validator/v10"
)

// CodeValidation is the error_code of a request that fails struct validation.
const CodeValidation = "validation_error"

// Validation writes validator errors as 400 with the failed fields. Field names come from the
// validator's tag name function (endpoint.NewValidator uses path, form, then json tags).
type Validation struct {
	Err error
}

func (r Validation) WriteTo(w http.ResponseWriter, req *http.Request) error {
	return JSON{
		Status: http.StatusBadRequest,
		Data: ErrorBody{
			ErrorCode:    CodeValidation,
			ErrorMessage: "request fields are invalid",
			Fields:       fieldErrors(r.Err),
		},
	}.WriteTo(w, req)
}

func fieldErrors(err error) []FieldError {
	var ve validator.ValidationErrors
	if !errors.As(err, &ve) {
		return nil
	}
	out := make([]FieldError, 0, len(ve))
	for _, fe := range ve {
		// Namespace is "<Struct>.items[0].name": drop the root struct name.
		_, field, _ := strings.Cut(fe.Namespace(), ".")
		out = append(out, FieldError{Field: field, Rule: fe.Tag()})
	}
	return out
}
