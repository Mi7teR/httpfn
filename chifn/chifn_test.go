package chifn_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/chifn"
	"github.com/Mi7teR/httpfn/response"
)

type order struct {
	ID   uint64 `json:"id"   path:"id"`
	Name string `json:"name" path:"name"`
	Note string `json:"note"             validate:"required"`
}

type item struct {
	Name string `json:"name" path:"name"`
}

type pair struct {
	A string `json:"a" path:"a"`
	B string `json:"b" path:"b"`
}

func handle(_ context.Context, req *order) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func handleItem(_ context.Context, req *item) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func handlePair(_ context.Context, req *pair) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func newRouter() http.Handler {
	eps := httpfn.New(httpfn.NewValidator(), nil)
	r := chi.NewRouter()
	r.Post("/orders/{id}", chifn.Handler(httpfn.Wrap(eps, handle)))
	r.Post("/plain", chifn.Handler(httpfn.Wrap(eps, handle)))
	r.Get("/items/{name}", chifn.Handler(httpfn.Wrap(eps, handleItem)))
	r.Get("/x/{a}/{b}", chifn.Handler(httpfn.Wrap(eps, handlePair)))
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
		{name: "encoded slash", method: http.MethodGet, target: "/items/a%2Fb", status: 200, wantName: "a/b"},
		{
			name:     "encoded at sign",
			method:   http.MethodGet,
			target:   "/items/user%40x.com",
			status:   200,
			wantName: "user@x.com",
		},
		{
			name:     "encoded slash, no double decode",
			method:   http.MethodGet,
			target:   "/items/a%252Fb",
			status:   200,
			wantName: "a%2Fb",
		},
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

// Once RawPath is set every segment of the request stays encoded in chi, so
// each one must be unescaped, not only the one that made Go set RawPath.
func TestTwoSegments(t *testing.T) {
	t.Parallel()

	w := do(t, http.MethodGet, "/x/a%20b/c%2Fd", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got pair
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, pair{A: "a b", B: "c/d"}, got)
}

// Plain chi binds the raw value when RawPath is set: this is why Handler exists.
func TestPlainChiBindsRaw(t *testing.T) {
	t.Parallel()

	eps := httpfn.New(httpfn.NewValidator(), nil)
	r := chi.NewRouter()
	r.Get("/items/{name}", httpfn.Wrap(eps, handleItem))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/items/a%2Fb", nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got item
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	assert.Equal(t, "a%2Fb", got.Name)
}
