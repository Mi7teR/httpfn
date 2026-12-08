package chifn_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mi7teR/httpfn"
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

type pair struct {
	A string `json:"a" path:"a"`
	B string `json:"b" path:"b"`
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

type pairEndpoint struct{}

func (pairEndpoint) Validate(*pair) error { return nil }

func (pairEndpoint) Handle(_ context.Context, req *pair) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func newRouter() http.Handler {
	r := chi.NewRouter()
	r.Post("/orders/{id}", httpfn.Wrap(orderEndpoint{}))
	r.Post("/plain", httpfn.Wrap(orderEndpoint{}))
	r.Get("/items/{name}", httpfn.Wrap(itemEndpoint{}))
	r.Get("/x/{a}/{b}", httpfn.Wrap(pairEndpoint{}))
	return r
}

func do(t *testing.T, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	newRouter().ServeHTTP(w, req)
	return w
}

func TestBinding(t *testing.T) {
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
			name:     "percent and slash, canonical encoding",
			method:   http.MethodGet,
			target:   "/items/a%252Fb",
			status:   200,
			wantName: "a%2Fb",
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
			w := do(t, tt.method, tt.target, tt.body)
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

// When the request path uses an encoding Go would not produce itself, Go sets
// r.URL.RawPath, chi routes on it and every path value of that request stays
// percent-encoded, unlike http.ServeMux.
// Pinned on purpose: this is what chi really binds, not what http.ServeMux does.
func TestRawPathValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target string
		want   map[string]string
	}{
		{name: "encoded slash", target: "/items/a%2Fb", want: map[string]string{"name": "a%2Fb"}},
		{name: "encoded at sign", target: "/items/user%40x.com", want: map[string]string{"name": "user%40x.com"}},
		{
			name:   "every segment stays raw",
			target: "/x/a%20b/c%2Fd",
			want:   map[string]string{"a": "a%20b", "b": "c%2Fd"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := do(t, http.MethodGet, tt.target, "")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var got map[string]string
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			assert.Equal(t, tt.want, got)
		})
	}
}
