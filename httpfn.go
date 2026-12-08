// Package httpfn turns a typed endpoint into an http.HandlerFunc: bind → validate → handle → write.
//
// An endpoint is a value that implements Endpoint[T] for a request struct T. It holds its
// dependencies and does both the validation and the work:
//
//	type CreateOrder struct{ store Store }
//
//	func (*CreateOrder) Validate(req *CreateRequest) error {
//		if req.Amount < 1 {
//			return errors.New("amount must be at least 1")
//		}
//		return nil
//	}
//
//	func (c *CreateOrder) Handle(ctx context.Context, req *CreateRequest) (response.Response, error) {
//		...
//	}
//
// and a route is one line: mux.Handle("POST /orders/{id}", httpfn.Wrap(&CreateOrder{store: s})).
// Wrap validates nothing itself: validation is the endpoint's job, and struct tags are not read.
// Errors are *apperr.Error; any other error from Validate becomes 400 validation_error with its
// text, and from Handle 500 internal_error. An error that implements response.Response is written
// as the response instead.
package httpfn

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"

	"github.com/Mi7teR/httpfn/apperr"
	"github.com/Mi7teR/httpfn/binder"
	"github.com/Mi7teR/httpfn/response"
)

// CodeInvalidRequest is the error_code of a request that cannot be parsed.
const CodeInvalidRequest = "invalid_request"

// CodeRequestTooLarge is the error_code of a request whose body is over the http.MaxBytesHandler cap.
const CodeRequestTooLarge = "request_too_large"

// Endpoint serves one route. T must be a struct: the request that Wrap binds from the HTTP request.
//
// One value serves every request concurrently, so an endpoint holds dependencies only (a store,
// a client); anything that belongs to a request lives in req or ctx.
type Endpoint[T any] interface {
	// Validate checks a bound request. Wrap validates nothing itself, so every check belongs here.
	// Return an *apperr.Error for an answer with its own status, or any other error for a plain
	// 400 validation_error with the error text.
	Validate(req *T) error
	// Handle does the work for a validated request. A nil response means 204.
	Handle(ctx context.Context, req *T) (response.Response, error)
}

// Wrap builds an http.HandlerFunc from ep. T must be a struct and ep must not be nil (a typed nil pointer counts); Wrap panics
// otherwise, when the route is built. Failures are logged through slog.Default(), looked up when
// they happen.
//
// The handler binds the request into a *T (binder.BindRequest), calls ep.Validate, then ep.Handle,
// and writes the response it returns. Wrap validates nothing itself; validation is the endpoint's job.
// Handle is not called after a Validate error.
//   - a request that cannot be parsed: 400 invalid_request;
//   - a body over the http.MaxBytesHandler cap: 413 request_too_large;
//   - an error from Validate or Handle that implements response.Response (directly or wrapped): written
//     as the response, before any other error rule;
//   - an *apperr.Error from Validate or Handle: the status of its kind;
//   - any other error from Validate: 400 validation_error with the error text as the message;
//   - any other error from Handle: 500;
//   - a nil response: 204;
//   - a response that fails to write: 500 internal_error, unless it has written something already,
//     in which case the failure is only logged.
func Wrap[T any](ep Endpoint[T]) http.HandlerFunc {
	if t := reflect.TypeFor[T](); t.Kind() != reflect.Struct {
		panic("httpfn: Wrap needs a struct request type, got " + t.String())
	}
	if isNil(ep) {
		panic("httpfn: Wrap needs a non-nil endpoint")
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		req, err := binder.BindRequest[T](r)
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			slog.Default().InfoContext(ctx, "request rejected", "error_code", CodeRequestTooLarge, "error", err)
			write(w, r, response.JSON{
				Status: http.StatusRequestEntityTooLarge,
				Data:   response.ErrorBody{ErrorCode: CodeRequestTooLarge, ErrorMessage: "request body too large"},
			})
			return
		}
		if err != nil {
			writeError(w, r, apperr.Wrap(apperr.KindInvalid, CodeInvalidRequest, "invalid request", err))
			return
		}
		if err = ep.Validate(req); err != nil {
			if writeAsResponse(w, r, err) {
				return
			}
			writeError(w, r, asValidation(err))
			return
		}
		resp, err := ep.Handle(ctx, req)
		if err != nil {
			if writeAsResponse(w, r, err) {
				return
			}
			writeError(w, r, err)
			return
		}
		if resp == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		write(w, r, resp)
	}
}

// isNil reports whether v is a nil interface or holds a nil pointer, map, func, chan or slice.
func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() { //nolint:exhaustive // only nilable kinds matter
	case reflect.Pointer, reflect.Map, reflect.Func, reflect.Chan, reflect.Slice, reflect.Interface:
		return rv.IsNil()
	default:
		return false
	}
}

// writeAsResponse writes err as the response if it implements response.Response, and reports whether it did.
// The rejection is logged with error_code when err (or an error it wraps) has an ErrorCode method.
func writeAsResponse(w http.ResponseWriter, r *http.Request, err error) bool {
	var rr response.Response
	if !errors.As(err, &rr) {
		return false
	}
	args := []any{"error", err}
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) {
		args = append([]any{"error_code", coded.ErrorCode()}, args...)
	}
	slog.Default().InfoContext(r.Context(), "request rejected", args...)
	write(w, r, rr)
	return true
}

func asValidation(err error) error {
	if ae, ok := errors.AsType[*apperr.Error](err); ok {
		return ae
	}
	return apperr.New(apperr.KindInvalid, response.CodeValidation, err.Error())
}

// LogFailure logs err of a request: kinds answered with 5xx as errors, others as rejections. Handlers
// that write their own error responses call it to log failures the same way Wrap does.
func LogFailure(ctx context.Context, err error) {
	ae := apperr.From(err)
	if response.StatusOf(ae.Kind) >= http.StatusInternalServerError {
		slog.Default().ErrorContext(ctx, "request failed", "error_code", ae.Code, "error", ae.Error())
		return
	}
	slog.Default().InfoContext(ctx, "request rejected", "error_code", ae.Code, "error", ae.Error())
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	LogFailure(r.Context(), err)
	write(w, r, response.Error{Err: apperr.From(err)})
}

// write sends resp. If resp fails before writing anything, the client gets 500 internal_error;
// if it has written already, an error body would corrupt the response, so the failure is only logged.
func write(w http.ResponseWriter, r *http.Request, resp response.Response) {
	tw := &trackingWriter{ResponseWriter: w}
	err := resp.WriteTo(tw, r)
	if err == nil {
		return
	}
	ctx := r.Context()
	slog.Default().ErrorContext(ctx, "write response", "error", err)
	if tw.wrote {
		return
	}
	if err = (response.Error{Err: err}).WriteTo(w, r); err != nil {
		slog.Default().ErrorContext(ctx, "write error response", "error", err)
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
