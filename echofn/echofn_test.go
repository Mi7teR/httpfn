package echofn_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/echofn"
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

// newRouter builds an echo router; unescape sets RouterConfig.UnescapePathParamValues.
func newRouter(unescape bool) http.Handler {
	r := echo.NewWithConfig(echo.Config{Router: echo.NewRouter(echo.RouterConfig{UnescapePathParamValues: unescape})})
	r.Add(http.MethodPost, "/orders/:id", echofn.Handler(httpfn.Wrap(orderEndpoint{})))
	r.Add(http.MethodPost, "/plain", echofn.Handler(httpfn.Wrap(orderEndpoint{})))
	r.Add(http.MethodGet, "/items/:name", echofn.Handler(httpfn.Wrap(itemEndpoint{})))
	return r
}

func do(t *testing.T, unescape bool, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	newRouter(unescape).ServeHTTP(w, req)
	return w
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
			w := do(t, true, tt.method, tt.target, tt.body)
			require.Equal(t, tt.status, w.Code, w.Body.String())

			// the router must not append its own error page: exactly one JSON value
			dec := json.NewDecoder(strings.NewReader(w.Body.String()))
			var raw map[string]any
			require.NoError(t, dec.Decode(&raw))
			assert.False(t, dec.More())

			if tt.code != "" {
				assert.Equal(t, tt.code, raw["error_code"])
				return
			}
			var got order
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			assert.Equal(t, tt.wantID, got.ID)
			assert.Equal(t, tt.wantNote, got.Note)
			assert.Equal(t, tt.wantName, got.Name)
		})
	}
}

// A non-canonical encoding (%2F, %40) makes echo match on URL.RawPath and hand out raw values unless
// RouterConfig.UnescapePathParamValues is set; ServeMux returns decoded values.
func TestEscapedSlash(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		unescape bool
		target   string
		want     string
	}{
		{"unescaping router, %2F", true, "/items/a%2Fb", "a/b"},
		{"unescaping router, no double decode", true, "/items/a%252Fb", "a%2Fb"},
		{"unescaping router, %40", true, "/items/user%40x.com", "user@x.com"},
		{"default router hands raw value", false, "/items/a%2Fb", "a%2Fb"},
		{"default router hands raw %40", false, "/items/user%40x.com", "user%40x.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := do(t, tt.unescape, http.MethodGet, tt.target, "")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var got item
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			assert.Equal(t, tt.want, got.Name)
		})
	}
}
