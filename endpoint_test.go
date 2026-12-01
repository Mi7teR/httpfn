package endpoint_test

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Mi7teR/endpoint"
	"github.com/Mi7teR/endpoint/apperr"
	"github.com/Mi7teR/endpoint/response"
)

type orderReq struct {
	Amount int    `json:"amount"   validate:"required,gte=1"`
	Order  string `json:"order_id" validate:"required"`
}

type checkedReq struct {
	A int `json:"a"`
	B int `json:"b"`
}

func (r *checkedReq) Validate() error {
	if r.A > r.B {
		return errors.New("a must not exceed b")
	}
	return nil
}

func capture() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})
	return slog.New(h), &buf
}

func do(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func TestWrap(t *testing.T) {
	l, _ := capture()
	e := endpoint.New(endpoint.NewValidator(), l)
	ok := endpoint.Wrap(e, func(_ context.Context, req *orderReq) (response.Response, error) {
		return response.JSON{Data: map[string]any{"amount": req.Amount}}, nil
	})
	failing := endpoint.Wrap(e, func(context.Context, *orderReq) (response.Response, error) {
		return nil, apperr.New(apperr.KindRejected, "amount_exceeded", "amount exceeded")
	})
	crashing := endpoint.Wrap(e, func(context.Context, *orderReq) (response.Response, error) {
		return nil, errors.New("nil pointer somewhere")
	})
	empty := endpoint.Wrap(e, func(context.Context, *orderReq) (response.Response, error) {
		return nil, nil //nolint:nilnil // nil response means 204, which this test checks
	})
	checked := endpoint.Wrap(e, func(context.Context, *checkedReq) (response.Response, error) {
		return response.Text{Body: "ok"}, nil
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
			`{"error_code":"validation_error","error_message":"request fields are invalid",
			"fields":[{"field":"amount","rule":"required"},{"field":"order_id","rule":"required"}]}`,
		},
		{"business error", failing, `{"amount":5,"order_id":"o"}`, 422,
			`{"error_code":"amount_exceeded","error_message":"amount exceeded"}`},
		{"plain error hides cause", crashing, `{"amount":5,"order_id":"o"}`, 500,
			`{"error_code":"internal_error","error_message":"internal error"}`},
		{"custom validate", checked, `{"a":2,"b":1}`, 400,
			`{"error_code":"validation_error","error_message":"a must not exceed b"}`},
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
	l, buf := capture()
	h := endpoint.Wrap(endpoint.New(endpoint.NewValidator(), l),
		func(context.Context, *sensitiveReq) (response.Response, error) { return response.Text{Body: "ok"}, nil })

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
			l, buf := capture()
			endpoint.New(endpoint.NewValidator(), l).LogFailure(context.Background(), tt.err)
			assert.Equal(t, tt.want, buf.String())
		})
	}
}

func TestWrapServeMuxPath(t *testing.T) {
	type getReq struct {
		ID   uint64 `path:"id"`
		Lang string `          form:"lang"`
	}
	l, _ := capture()
	e := endpoint.New(endpoint.NewValidator(), l)
	h := endpoint.Wrap(e, func(_ context.Context, r *getReq) (response.Response, error) {
		return response.JSON{Data: map[string]any{"id": r.ID, "lang": r.Lang}}, nil
	})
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

func TestNewNilLogger(t *testing.T) {
	l, buf := capture()
	prev := slog.Default()
	slog.SetDefault(l)
	t.Cleanup(func() { slog.SetDefault(prev) })

	h := endpoint.Wrap(endpoint.New(endpoint.NewValidator(), nil),
		func(context.Context, *orderReq) (response.Response, error) { return nil, errors.New("boom") })
	w := do(h, `{"amount":5,"order_id":"o"}`)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, buf.String(), "request failed")
}

func TestWrapWriteFailure(t *testing.T) {
	tmpl := template.Must(template.New("p").Parse(`{{template "nope"}}`))
	l, buf := capture()
	h := endpoint.Wrap(endpoint.New(endpoint.NewValidator(), l),
		func(context.Context, *orderReq) (response.Response, error) {
			return response.Template{Tmpl: tmpl, Name: "p", Data: map[string]any{}}, nil
		})
	w := do(h, `{"amount":5,"order_id":"o"}`)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error_code":"internal_error","error_message":"internal error"}`, w.Body.String())
	assert.Contains(t, buf.String(), "write response")
}
