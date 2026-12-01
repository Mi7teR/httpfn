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

// CodeRequestTooLarge is the error_code of a request whose body is over the http.MaxBytesHandler cap.
const CodeRequestTooLarge = "request_too_large"

// Func handles a bound and validated request. T must be a struct. A nil response means 204.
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
// A nil v means NewValidator(); a nil l means slog.Default().
func New(v *validator.Validate, l *slog.Logger) *Endpoints {
	if v == nil {
		v = NewValidator()
	}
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

// Wrap builds an http.HandlerFunc from fn. T must be a struct; Wrap panics otherwise.
//
// The handler binds the request into a *T (binder.BindRequest), checks its `validate` tags, then
// calls Validate if *T is Validatable, then calls fn and writes the response it returns:
//   - a request that cannot be parsed: 400 invalid_request;
//   - a body over the http.MaxBytesHandler cap: 413 request_too_large;
//   - failed `validate` tags: 400 validation_error with the failed fields;
//   - a plain error from Validate: 400 validation_error with the error text as the message;
//   - an *apperr.Error from Validate or fn: the status of its kind; any other error from fn: 500;
//   - a nil response: 204;
//   - a response that fails to write: 500 internal_error, unless it has written something already,
//     in which case the failure is only logged.
func Wrap[T any](e *Endpoints, fn Func[T]) http.HandlerFunc {
	if t := reflect.TypeFor[T](); t.Kind() != reflect.Struct {
		panic("endpoint: Wrap needs a struct request type, got " + t.String())
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		req, err := binder.BindRequest[T](r)
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			e.log.InfoContext(ctx, "request rejected", "error_code", CodeRequestTooLarge, "error", err)
			e.write(w, r, response.JSON{
				Status: http.StatusRequestEntityTooLarge,
				Data:   response.ErrorBody{ErrorCode: CodeRequestTooLarge, ErrorMessage: "request body too large"},
			})
			return
		}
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
	return apperr.New(apperr.KindInvalid, response.CodeValidation, err.Error())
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

// write sends resp. If resp fails before writing anything, the client gets 500 internal_error;
// if it has written already, an error body would corrupt the response, so the failure is only logged.
func (e *Endpoints) write(w http.ResponseWriter, r *http.Request, resp response.Response) {
	tw := &trackingWriter{ResponseWriter: w}
	err := resp.WriteTo(tw, r)
	if err == nil {
		return
	}
	ctx := r.Context()
	e.log.ErrorContext(ctx, "write response", "error", err)
	if tw.wrote {
		return
	}
	if err = (response.Error{Err: err}).WriteTo(w, r); err != nil {
		e.log.ErrorContext(ctx, "write error response", "error", err)
	}
}

// trackingWriter records whether a response has started. Unwrap lets http.ResponseController reach
// the features of the underlying writer.
type trackingWriter struct {
	http.ResponseWriter

	wrote bool
}

func (t *trackingWriter) WriteHeader(code int) {
	t.wrote = true
	t.ResponseWriter.WriteHeader(code)
}

func (t *trackingWriter) Write(b []byte) (int, error) {
	t.wrote = true
	return t.ResponseWriter.Write(b)
}

// FlushError is what http.ResponseController.Flush calls; a flush sends the headers, so it counts
// as written.
func (t *trackingWriter) FlushError() error {
	t.wrote = true
	return http.NewResponseController(t.ResponseWriter).Flush()
}

func (t *trackingWriter) Unwrap() http.ResponseWriter { return t.ResponseWriter }
