package httpfn_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/apperr"
	"github.com/Mi7teR/httpfn/response"
)

// orderReq has validate tags on purpose: Wrap must not enforce them (TestWrapDoesNotEnforceTags).
type orderReq struct {
	Amount int    `json:"amount"   validate:"required,gte=1"`
	Order  string `json:"order_id" validate:"required"`
}

type checkedReq struct {
	A int `json:"a"`
	B int `json:"b"`
}

type rejectedReq struct{}

// checkOrder is a plain Validate, as an endpoint would write it.
func checkOrder(req *orderReq) error {
	if req.Amount < 1 {
		return errors.New("amount must be at least 1")
	}
	if req.Order == "" {
		return errors.New("order_id is required")
	}
	return nil
}

// stub is a test endpoint made of two optional functions.
type stub[T any] struct {
	validate func(*T) error // nil means return nil
	handle   func(context.Context, *T) (response.Response, error)
}

func (s stub[T]) Validate(req *T) error {
	if s.validate == nil {
		return nil
	}
	return s.validate(req)
}

func (s stub[T]) Handle(ctx context.Context, req *T) (response.Response, error) {
	return s.handle(ctx, req)
}

// structEndpoint is an endpoint with pointer-receiver methods.
type structEndpoint struct{}

func (*structEndpoint) Validate(*orderReq) error { return nil }

func (*structEndpoint) Handle(context.Context, *orderReq) (response.Response, error) {
	return response.Text{Body: "ok"}, nil
}

func checkAB(r *checkedReq) error {
	if r.A > r.B {
		return errors.New("a must not exceed b")
	}
	return nil
}

// capture makes slog.Default() write to the returned buffer until the test ends. It swaps a
// global, so tests that call it must not use t.Parallel().
func capture(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})
	prev := slog.Default()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func do(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func TestWrap(t *testing.T) {
	capture(t)
	ok := httpfn.Wrap(
		stub[orderReq]{validate: checkOrder, handle: func(_ context.Context, req *orderReq) (response.Response, error) {
			return response.JSON{Data: map[string]any{"amount": req.Amount}}, nil
		}},
	)
	failing := httpfn.Wrap(
		stub[orderReq]{validate: checkOrder, handle: func(context.Context, *orderReq) (response.Response, error) {
			return nil, apperr.New(apperr.KindRejected, "amount_exceeded", "amount exceeded")
		}},
	)
	crashing := httpfn.Wrap(
		stub[orderReq]{validate: checkOrder, handle: func(context.Context, *orderReq) (response.Response, error) {
			return nil, errors.New("nil pointer somewhere")
		}},
	)
	empty := httpfn.Wrap(
		stub[orderReq]{validate: checkOrder, handle: func(context.Context, *orderReq) (response.Response, error) {
			return nil, nil //nolint:nilnil // nil response means 204, which this test checks
		}},
	)
	checked := httpfn.Wrap(stub[checkedReq]{
		validate: checkAB,
		handle: func(context.Context, *checkedReq) (response.Response, error) {
			return response.Text{Body: "ok"}, nil
		},
	})
	rejected := httpfn.Wrap(stub[rejectedReq]{
		validate: func(*rejectedReq) error {
			return apperr.New(apperr.KindRejected, "not_allowed", "not allowed")
		},
		handle: func(context.Context, *rejectedReq) (response.Response, error) {
			return response.Text{Body: "ok"}, nil
		},
	})

	tests := []struct {
		name     string
		h        http.HandlerFunc
		body     string
		wantCode int
		wantBody string
	}{
		{"ok", ok, `{"amount":5,"order_id":"o"}`, 200, `{"amount":5}`},
		{"bad json", ok, `{"amount":`, 400, `{"error_code":"invalid_request","error_message":"invalid request"}`},
		{
			"validation",
			ok,
			`{"amount":0}`,
			400,
			`{"error_code":"validation_error","error_message":"amount must be at least 1"}`,
		},
		{"business error", failing, `{"amount":5,"order_id":"o"}`, 422,
			`{"error_code":"amount_exceeded","error_message":"amount exceeded"}`},
		{"plain error hides cause", crashing, `{"amount":5,"order_id":"o"}`, 500,
			`{"error_code":"internal_error","error_message":"internal error"}`},
		{"custom validate", checked, `{"a":2,"b":1}`, 400,
			`{"error_code":"validation_error","error_message":"a must not exceed b"}`},
		{"validate returns apperr as is", rejected, `{}`, 422,
			`{"error_code":"not_allowed","error_message":"not allowed"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(tt.h, tt.body)
			assert.Equal(t, tt.wantCode, w.Code)
			assert.JSONEq(t, tt.wantBody, w.Body.String())
		})
	}

	w := do(empty, `{"amount":5,"order_id":"o"}`)
	assert.Equal(t, http.StatusNoContent, w.Code)
}

func TestWrapDoesNotLogRequestBytes(t *testing.T) {
	const secret = "s3cr3t-value-0042"
	type sensitiveReq struct {
		Section struct {
			Secret int `json:"secret"`
		} `json:"section"`
	}
	buf := capture(t)
	h := httpfn.Wrap(stub[sensitiveReq]{
		handle: func(context.Context, *sensitiveReq) (response.Response, error) { return response.Text{Body: "ok"}, nil },
	},
	)

	w := do(h, `{"section":{"secret":"`+secret+`"}}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error_code":"invalid_request","error_message":"invalid request"}`, w.Body.String())
	assert.Contains(t, buf.String(), "request rejected")
	assert.NotContains(t, buf.String(), secret)
}

func TestLogFailure(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"5xx kind is an error", apperr.New(apperr.KindUpstream, "server_error", "backend failed"),
			`level=ERROR msg="request failed" error_code=server_error error="server_error: backend failed"` + "\n"},
		{
			"other kinds are rejections",
			apperr.New(apperr.KindNotFound, "order_not_found", "order not found"),
			`level=INFO msg="request rejected" error_code=order_not_found error="order_not_found: order not found"` + "\n",
		},
		{
			"plain error is internal",
			errors.New("boom"),
			`level=ERROR msg="request failed" error_code=internal_error error="internal_error: internal error: boom"` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := capture(t)
			httpfn.LogFailure(context.Background(), tt.err)
			assert.Equal(t, tt.want, buf.String())
		})
	}
}

func TestWrapServeMuxPath(t *testing.T) {
	type getReq struct {
		ID   uint64 `path:"id"`
		Lang string `          form:"lang"`
	}
	capture(t)
	h := httpfn.Wrap(stub[getReq]{handle: func(_ context.Context, r *getReq) (response.Response, error) {
		return response.JSON{Data: map[string]any{"id": r.ID, "lang": r.Lang}}, nil
	}})
	mux := http.NewServeMux()
	mux.Handle("GET /orders/{id}", h)
	mux.Handle("GET /orders", h)

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders/42?lang=en", nil))
	assert.JSONEq(t, `{"id":42,"lang":"en"}`, w.Body.String())

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders", nil))
	assert.JSONEq(t, `{"id":0,"lang":""}`, w.Body.String())

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders/abc", nil))
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestWrapWriteFailure(t *testing.T) {
	tmpl := template.Must(template.New("p").Parse(`{{template "nope"}}`))
	buf := capture(t)
	h := httpfn.Wrap(
		stub[orderReq]{validate: checkOrder, handle: func(context.Context, *orderReq) (response.Response, error) {
			return response.Template{Tmpl: tmpl, Name: "p", Data: map[string]any{}}, nil
		}},
	)
	w := do(h, `{"amount":5,"order_id":"o"}`)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error_code":"internal_error","error_message":"internal error"}`, w.Body.String())
	assert.Contains(t, buf.String(), "write response")
}

func TestWrapValidateLogsCauseOnce(t *testing.T) {
	buf := capture(t)
	h := httpfn.Wrap(stub[checkedReq]{
		validate: checkAB,
		handle:   func(context.Context, *checkedReq) (response.Response, error) { return response.Text{Body: "ok"}, nil },
	})
	do(h, `{"a":2,"b":1}`)
	const want = `level=INFO msg="request rejected" error_code=validation_error ` +
		`error="validation_error: a must not exceed b"` + "\n"
	assert.Equal(t, want, buf.String())
}

// partial writes a status and part of a body, then fails.
type partial struct{}

func (partial) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("partial"))
	return errors.New("stream broken")
}

// headerCounter counts WriteHeader calls.
type headerCounter struct {
	*httptest.ResponseRecorder

	headers int
}

func (c *headerCounter) WriteHeader(code int) {
	c.headers++
	c.ResponseRecorder.WriteHeader(code)
}

func TestWrapWriteFailureAfterWrite(t *testing.T) {
	buf := capture(t)
	h := httpfn.Wrap(stub[orderReq]{
		validate: checkOrder,
		handle:   func(context.Context, *orderReq) (response.Response, error) { return partial{}, nil },
	},
	)
	w := &headerCounter{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"amount":5,"order_id":"o"}`))
	r.Header.Set("Content-Type", "application/json")
	h(w, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "partial", w.Body.String())
	assert.Equal(t, 1, w.headers)
	assert.Contains(t, buf.String(), "write response")
	assert.Contains(t, buf.String(), "stream broken")
}

// flushing writes a body and flushes it through http.ResponseController.
type flushing struct{}

func (flushing) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	if _, err := w.Write([]byte("chunk")); err != nil {
		return err
	}
	return http.NewResponseController(w).Flush()
}

func TestWrapResponseCanFlush(t *testing.T) {
	buf := capture(t)
	h := httpfn.Wrap(stub[orderReq]{
		validate: checkOrder,
		handle:   func(context.Context, *orderReq) (response.Response, error) { return flushing{}, nil },
	},
	)
	w := do(h, `{"amount":5,"order_id":"o"}`)
	assert.True(t, w.Flushed)
	assert.Equal(t, "chunk", w.Body.String())
	assert.Empty(t, buf.String())
}

func TestWrapNonStructPanics(t *testing.T) {
	assert.PanicsWithValue(t, "httpfn: Wrap needs a struct request type, got int", func() {
		httpfn.Wrap(stub[int]{})
	})
}

func TestWrapBodyTooLarge(t *testing.T) {
	buf := capture(t)
	h := httpfn.Wrap(stub[orderReq]{
		validate: checkOrder,
		handle:   func(context.Context, *orderReq) (response.Response, error) { return response.Text{Body: "ok"}, nil },
	},
	)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"amount":5,"order_id":"o"}`))
	r.Header.Set("Content-Type", "application/json")
	http.MaxBytesHandler(h, 8).ServeHTTP(w, r)

	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	assert.JSONEq(t, `{"error_code":"request_too_large","error_message":"request body too large"}`, w.Body.String())
	assert.Contains(t, buf.String(), "error_code=request_too_large")
}

func TestWrapDoesNotEnforceTags(t *testing.T) {
	capture(t)
	var handled bool
	h := httpfn.Wrap(stub[orderReq]{
		handle: func(context.Context, *orderReq) (response.Response, error) {
			handled = true
			return response.Text{Body: "ok"}, nil
		},
	})
	w := do(h, `{"amount":0}`)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.True(t, handled)
}

func TestWrapHandleSkippedOnValidateError(t *testing.T) {
	buf := capture(t)
	var handled bool
	h := httpfn.Wrap(stub[orderReq]{
		validate: func(*orderReq) error { return errors.New("x") },
		handle: func(context.Context, *orderReq) (response.Response, error) {
			handled = true
			return response.Text{Body: "ok"}, nil
		},
	})
	w := do(h, `{"amount":5,"order_id":"o"}`)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{"error_code":"validation_error","error_message":"x"}`, w.Body.String())
	assert.False(t, handled)
	assert.Contains(t, buf.String(), `level=INFO msg="request rejected" error_code=validation_error`)
}

func TestWrapWrappedValidateErrors(t *testing.T) {
	capture(t)
	tests := []struct {
		name     string
		validate func(*orderReq) error
		wantCode int
		wantBody string
	}{
		{
			"wrapped apperr",
			func(*orderReq) error {
				return fmt.Errorf("x: %w", apperr.New(apperr.KindRejected, "not_allowed", "not allowed"))
			},
			422,
			`{"error_code":"not_allowed","error_message":"not allowed"}`,
		},
		{
			"direct apperr",
			func(*orderReq) error { return apperr.New(apperr.KindInvalid, "bad", "bad") },
			400,
			`{"error_code":"bad","error_message":"bad"}`,
		},
		{
			"wrapped plain error",
			func(*orderReq) error { return fmt.Errorf("x: %w", errors.New("y")) },
			400,
			`{"error_code":"validation_error","error_message":"x: y"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := httpfn.Wrap(stub[orderReq]{
				validate: tt.validate,
				handle:   func(context.Context, *orderReq) (response.Response, error) { return response.Text{}, nil },
			})
			w := do(h, `{}`)
			assert.Equal(t, tt.wantCode, w.Code)
			assert.JSONEq(t, tt.wantBody, w.Body.String())
		})
	}
}

func TestWrapValidateSeesBoundRequest(t *testing.T) {
	var got orderReq
	h := httpfn.Wrap(stub[orderReq]{
		validate: func(req *orderReq) error { got = *req; return nil },
		handle:   func(context.Context, *orderReq) (response.Response, error) { return nil, nil }, //nolint:nilnil // 204
	})
	do(h, `{"amount":5,"order_id":"o"}`)

	assert.Equal(t, orderReq{Amount: 5, Order: "o"}, got)
}

func TestWrapNilEndpointPanics(t *testing.T) {
	const want = "httpfn: Wrap needs a non-nil endpoint"
	assert.PanicsWithValue(t, want, func() { httpfn.Wrap[orderReq](nil) })
	assert.PanicsWithValue(t, want, func() {
		var ep *structEndpoint
		httpfn.Wrap(ep)
	})
	assert.NotPanics(t, func() { httpfn.Wrap(&structEndpoint{}) })
}

func TestWrapConcurrentRequests(t *testing.T) {
	h := httpfn.Wrap(stub[orderReq]{
		handle: func(_ context.Context, req *orderReq) (response.Response, error) {
			return response.JSON{Data: req.Order}, nil
		},
	})
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			id := "o" + strconv.Itoa(i)
			w := do(h, `{"amount":5,"order_id":"`+id+`"}`)
			assert.JSONEq(t, `"`+id+`"`, w.Body.String())
		})
	}
	wg.Wait()
}

// teapotError is an error that writes its own response.
type teapotError struct{}

func (teapotError) Error() string { return "teapot error" }

func (teapotError) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	w.WriteHeader(http.StatusTeapot)
	_, err := w.Write([]byte("teapot"))
	return err
}

// apperrTeapotError is both a response and an *apperr.Error underneath: the response wins.
type apperrTeapotError struct{ teapotError }

func (apperrTeapotError) Unwrap() error {
	return apperr.New(apperr.KindRejected, "not_allowed", "not allowed")
}

func TestWrapErrorAsResponse(t *testing.T) {
	tests := []struct {
		name     string
		validate func(*orderReq) error
		handle   func(context.Context, *orderReq) (response.Response, error)
		handled  bool
	}{
		{
			name:     "validate",
			validate: func(*orderReq) error { return teapotError{} },
		},
		{
			name:     "validate wrapped",
			validate: func(*orderReq) error { return fmt.Errorf("x: %w", teapotError{}) },
		},
		{
			name: "handle",
			handle: func(context.Context, *orderReq) (response.Response, error) {
				return nil, teapotError{}
			},
			handled: true,
		},
		{
			name: "handle wrapped",
			handle: func(context.Context, *orderReq) (response.Response, error) {
				return nil, fmt.Errorf("x: %w", teapotError{})
			},
			handled: true,
		},
		{
			name:     "wins over apperr",
			validate: func(*orderReq) error { return apperrTeapotError{} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := capture(t)
			var handled bool
			h := httpfn.Wrap(stub[orderReq]{
				validate: tt.validate,
				handle: func(ctx context.Context, req *orderReq) (response.Response, error) {
					handled = true
					if tt.handle != nil {
						return tt.handle(ctx, req)
					}
					return response.Text{Body: "ok"}, nil
				},
			})
			w := do(h, `{}`)

			assert.Equal(t, http.StatusTeapot, w.Code)
			assert.Equal(t, "teapot", w.Body.String())
			assert.Equal(t, tt.handled, handled)
			assert.Contains(t, buf.String(), `level=INFO msg="request rejected" error=`)
		})
	}
}

// codedTeapotError is a teapotError that names its error code for the log.
type codedTeapotError struct{ teapotError }

func (codedTeapotError) ErrorCode() string { return "teapot" }

func TestWrapErrorAsResponseLogsErrorCode(t *testing.T) {
	buf := capture(t)
	h := httpfn.Wrap(stub[orderReq]{
		validate: func(*orderReq) error { return fmt.Errorf("x: %w", codedTeapotError{}) },
	})
	w := do(h, `{}`)

	assert.Equal(t, http.StatusTeapot, w.Code)
	assert.Equal(t, `level=INFO msg="request rejected" error_code=teapot error="x: teapot error"`+"\n", buf.String())
}
