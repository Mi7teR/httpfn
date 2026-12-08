package fiberfn_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/fiberfn"
	"github.com/Mi7teR/httpfn/response"
)

type order struct {
	ID   uint64 `json:"id"   path:"id"`
	Name string `json:"name" path:"name"`
	Note string `json:"note"`
}

type item struct {
	Name string `json:"name" path:"name"`
}

type orderEndpoint struct{}

func (orderEndpoint) Validate(req *order) error {
	if req.Note == "" {
		return errors.New("note is required")
	}
	return nil
}

func (orderEndpoint) Handle(_ context.Context, req *order) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

type itemEndpoint struct{}

func (itemEndpoint) Validate(*item) error { return nil }

func (itemEndpoint) Handle(_ context.Context, req *item) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

// newApp builds a fiber app; unescape sets Config.UnescapePath.
func newApp(unescape bool) *fiber.App {
	app := fiber.New(fiber.Config{UnescapePath: unescape})
	app.Post("/orders/:id", fiberfn.Handler(httpfn.Wrap(orderEndpoint{})))
	app.Post("/plain", fiberfn.Handler(httpfn.Wrap(orderEndpoint{})))
	app.Get("/items/:name", fiberfn.Handler(httpfn.Wrap(itemEndpoint{})))
	return app
}

func do(t *testing.T, app *fiber.App, method, target, body string) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, b
}

func TestHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		method   string
		target   string
		body     string
		status   int
		code     string
		wantID   uint64
		wantNote string
		wantName string
	}{
		{
			name:     "binds path and body",
			method:   http.MethodPost,
			target:   "/orders/7",
			body:     `{"note":"x"}`,
			status:   200,
			wantID:   7,
			wantNote: "x",
		},
		{
			name:   "validation",
			method: http.MethodPost,
			target: "/orders/7",
			body:   `{}`,
			status: 400,
			code:   "validation_error",
		},
		{
			name:   "bad int",
			method: http.MethodPost,
			target: "/orders/abc",
			body:   `{"note":"x"}`,
			status: 400,
			code:   "invalid_request",
		},
		{
			name:   "overflow",
			method: http.MethodPost,
			target: "/orders/18446744073709551616",
			body:   `{"note":"x"}`,
			status: 400,
			code:   "invalid_request",
		},
		{name: "escaped segment", method: http.MethodGet, target: "/items/a%20b", status: 200, wantName: "a b"},
		{name: "no double decode", method: http.MethodGet, target: "/items/a%2520b", status: 200, wantName: "a%20b"},
		{
			name:     "route without params",
			method:   http.MethodPost,
			target:   "/plain",
			body:     `{"note":"x"}`,
			status:   200,
			wantID:   0,
			wantNote: "x",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, body := do(t, newApp(true), tt.method, tt.target, tt.body)
			require.Equal(t, tt.status, code, string(body))

			// the router must not append its own error page: exactly one JSON value
			dec := json.NewDecoder(bytes.NewReader(body))
			var raw map[string]any
			require.NoError(t, dec.Decode(&raw))
			assert.False(t, dec.More())

			if tt.code != "" {
				assert.Equal(t, tt.code, raw["error_code"])
				return
			}
			var got order
			require.NoError(t, json.Unmarshal(body, &got))
			assert.Equal(t, tt.wantID, got.ID)
			assert.Equal(t, tt.wantNote, got.Note)
			assert.Equal(t, tt.wantName, got.Name)
		})
	}
}

// fiber normalises the path before matching: by default escapes other than
// unreserved characters stay encoded in params; Config.UnescapePath decodes
// every escape, like http.ServeMux. An encoded slash does not reach the handler
// either way: the router decodes it before matching (UnescapePath) or the
// net/http bridge refuses the request (default), both answer 404.
func TestEscapedSlash(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		unescape bool
		target   string
		status   int
		want     string
	}{
		{"unescaping app, %2F is 404", true, "/items/a%2Fb", http.StatusNotFound, ""},
		{"unescaping app, no double decode", true, "/items/a%252Fb", http.StatusOK, "a%2Fb"},
		{"unescaping app, space", true, "/items/a%20b", http.StatusOK, "a b"},
		{"default app, %2F is 404", false, "/items/a%2Fb", http.StatusNotFound, ""},
		{"default app hands raw value", false, "/items/a%252Fb", http.StatusOK, "a%252Fb"},
		{"default app, space stays raw", false, "/items/a%20b", http.StatusOK, "a%20b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, body := do(t, newApp(tt.unescape), http.MethodGet, tt.target, "")
			require.Equal(t, tt.status, code, string(body))
			if tt.status != http.StatusOK {
				return
			}
			var got item
			require.NoError(t, json.Unmarshal(body, &got))
			assert.Equal(t, tt.want, got.Name)
		})
	}
}

// fiber reuses buffers between requests: each request must bind its own id.
func TestSequentialRequests(t *testing.T) {
	t.Parallel()

	app := newApp(true)
	for _, id := range []uint64{1, 22, 333} {
		code, body := do(t, app, http.MethodPost, "/orders/"+strconv.FormatUint(id, 10), `{"note":"x"}`)
		require.Equal(t, http.StatusOK, code, string(body))
		var got order
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, id, got.ID)
	}
}

type ctxKey struct{}

// After the bridge r.Context() is the *fasthttp.RequestCtx itself: a context
// stored with c.SetContext is not what the handler sees.
func TestContextIsRequestCtx(t *testing.T) {
	t.Parallel()

	var isCtx bool
	var viaValue any
	inner := func(_ http.ResponseWriter, r *http.Request) {
		_, isCtx = r.Context().(*fasthttp.RequestCtx)
		viaValue = r.Context().Value(ctxKey{})
	}
	app := fiber.New()
	app.Use(func(c fiber.Ctx) error {
		c.SetContext(context.WithValue(c.Context(), ctxKey{}, "v"))
		return c.Next()
	})
	app.Get("/", fiberfn.Handler(inner))

	code, _ := do(t, app, http.MethodGet, "/", "")
	require.Equal(t, http.StatusOK, code)
	assert.True(t, isCtx)
	assert.Nil(t, viaValue)
}
