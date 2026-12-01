// Package endpoint turns a typed handler into an http.HandlerFunc: bind → validate → handle → write.
//
// A handler is a plain function of a request struct:
//
//	func (h *Handler) Create(ctx context.Context, req *CreateRequest) (response.Response, error)
//
// and a route is one line: mux.Handle("POST /orders/{id}", endpoint.Wrap(eps, h.Create)).
// Struct tags `validate` are checked first; a request that needs more implements Validatable.
// Errors are *apperr.Error; anything else becomes 500 internal_error.
package endpoint

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/Mi7teR/endpoint/apperr"
	"github.com/Mi7teR/endpoint/binder"
	"github.com/Mi7teR/endpoint/response"
)

// CodeInvalidRequest is the error_code of a request that cannot be parsed.
const CodeInvalidRequest = "invalid_request"

// Func handles a bound and validated request. A nil response means 204.
type Func[T any] func(ctx context.Context, req *T) (response.Response, error)

// Validatable is implemented by requests that need checks beyond struct tags.
// A plain error from Validate is shown to the client as a validation_error message.
type Validatable interface {
	Validate() error
}

// Endpoints holds what every endpoint shares.
type Endpoints struct {
	validate *validator.Validate
	log      *slog.Logger
}

// New returns Endpoints that validate requests with v and log failures to l.
// A nil l means slog.Default().
func New(v *validator.Validate, l *slog.Logger) *Endpoints {
	if l == nil {
		l = slog.Default()
	}
	return &Endpoints{validate: v, log: l}
}

// NewValidator returns a validator that names fields by their path, form or json tag, so
// validation errors show the names clients send.
func NewValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(fieldName)
	return v
}

func fieldName(f reflect.StructField) string {
	for _, tag := range []string{"path", "form", "json"} {
		name, _, _ := strings.Cut(f.Tag.Get(tag), ",")
		if name != "" && name != "-" {
			return name
		}
	}
	return f.Name
}

// Wrap builds an http.HandlerFunc from fn.
func Wrap[T any](e *Endpoints, fn Func[T]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		req, err := binder.BindRequest[T](r)
		if err != nil {
			e.writeError(w, r, apperr.Wrap(apperr.KindInvalid, CodeInvalidRequest, "invalid request", err))
			return
		}
		if err = e.validate.StructCtx(ctx, req); err != nil {
			if _, ok := errors.AsType[validator.ValidationErrors](err); ok {
				e.log.InfoContext(ctx, "request rejected", "error_code", response.CodeValidation, "error", err)
				e.write(w, r, response.Validation{Err: err})
				return
			}
			e.writeError(w, r, err)
			return
		}
		if v, ok := any(req).(Validatable); ok {
			if err = v.Validate(); err != nil {
				e.writeError(w, r, asValidation(err))
				return
			}
		}
		resp, err := fn(ctx, req)
		if err != nil {
			e.writeError(w, r, err)
			return
		}
		if resp == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		e.write(w, r, resp)
	}
}

func asValidation(err error) error {
	if ae, ok := errors.AsType[*apperr.Error](err); ok {
		return ae
	}
	return apperr.Wrap(apperr.KindInvalid, response.CodeValidation, err.Error(), err)
}

// LogFailure logs err of a request: kinds answered with 5xx as errors, others as rejections. Handlers
// that write their own error responses call it to log failures the same way Wrap does.
func (e *Endpoints) LogFailure(ctx context.Context, err error) {
	ae := apperr.From(err)
	if response.StatusOf(ae.Kind) >= http.StatusInternalServerError {
		e.log.ErrorContext(ctx, "request failed", "error_code", ae.Code, "error", ae.Error())
		return
	}
	e.log.InfoContext(ctx, "request rejected", "error_code", ae.Code, "error", ae.Error())
}

func (e *Endpoints) writeError(w http.ResponseWriter, r *http.Request, err error) {
	e.LogFailure(r.Context(), err)
	e.write(w, r, response.Error{Err: apperr.From(err)})
}

// write sends resp. Responses write nothing before they can fail, so on a failure the error
// response still fits into the untouched writer.
func (e *Endpoints) write(w http.ResponseWriter, r *http.Request, resp response.Response) {
	err := resp.WriteTo(w, r)
	if err == nil {
		return
	}
	ctx := r.Context()
	e.log.ErrorContext(ctx, "write response", "error", err)
	if err = (response.Error{Err: err}).WriteTo(w, r); err != nil {
		e.log.ErrorContext(ctx, "write error response", "error", err)
	}
}
