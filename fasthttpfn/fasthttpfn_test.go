package fasthttpfn_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"testing"
	"unsafe"

	"github.com/fasthttp/router"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttputil"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/fasthttpfn"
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

func handle(_ context.Context, req *order) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func handleItem(_ context.Context, req *item) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func newRouter() *router.Router {
	eps := httpfn.New(httpfn.NewValidator(), nil)
	r := router.New()
	r.POST("/orders/{id}", fasthttpfn.Handler(httpfn.Wrap(eps, handle)))
	r.POST("/plain", fasthttpfn.Handler(httpfn.Wrap(eps, handle)))
	r.GET("/items/{name}", fasthttpfn.Handler(httpfn.Wrap(eps, handleItem)))
	return r
}

// serve runs h on an in-memory listener and returns a client wired to it, so
// requests go through the real fasthttp parser and server loop.
func serve(t *testing.T, h fasthttp.RequestHandler) *fasthttp.Client {
	t.Helper()
	ln := fasthttputil.NewInmemoryListener()
	srv := &fasthttp.Server{Handler: h}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	return &fasthttp.Client{Dial: func(string) (net.Conn, error) { return ln.Dial() }}
}

func do(t *testing.T, c *fasthttp.Client, method, target, body string) (int, []byte) {
	t.Helper()
	req := fasthttp.AcquireRequest()
	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseRequest(req)
	defer fasthttp.ReleaseResponse(resp)
	req.Header.SetMethod(method)
	req.SetRequestURI("http://example.test" + target)
	req.Header.SetContentType("application/json")
	if body != "" {
		req.SetBodyString(body)
	}
	require.NoError(t, c.Do(req, resp))
	return resp.StatusCode(), bytes.Clone(resp.Body())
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
		{
			name:     "route without params",
			method:   http.MethodPost,
			target:   "/plain",
			body:     `{"note":"x"}`,
			status:   200,
			wantID:   0,
			wantNote: "x",
		},
		{name: "unreserved item", method: http.MethodGet, target: "/items/ab", status: 200, wantName: "ab"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, body := do(t, serve(t, newRouter().Handler), tt.method, tt.target, tt.body)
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

// fasthttp normalises the request path before the router sees it: an encoded
// slash is decoded into a real one, so the router splits the segment and
// answers 404 (like gin). Other escapes stay percent-encoded in params and
// fasthttp/router has no option to decode them, unlike http.ServeMux. The
// adapter passes values through untouched, so it never double-decodes.
func TestEscapedSegments(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target string
		status int
		want   string
	}{
		{"space stays raw", "/items/a%20b", http.StatusOK, "a%20b"},
		{"encoded slash is 404", "/items/a%2Fb", http.StatusNotFound, ""},
		{"no double decode", "/items/a%2520b", http.StatusOK, "a%2520b"},
		{"no double decode of slash", "/items/a%252Fb", http.StatusOK, "a%252Fb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			code, body := do(t, serve(t, newRouter().Handler), http.MethodGet, tt.target, "")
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

// Sequential requests on one keep-alive connection reuse fasthttp buffers:
// each must bind its own id.
func TestSequentialRequests(t *testing.T) {
	t.Parallel()

	c := serve(t, newRouter().Handler)
	for _, id := range []uint64{1, 22, 333} {
		code, body := do(t, c, http.MethodPost, "/orders/"+strconv.FormatUint(id, 10), `{"note":"x"}`)
		require.Equal(t, http.StatusOK, code, string(body))
		var got order
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, id, got.ID)
	}
}

// fasthttp/router copies its params, so the router alone cannot show a missing
// clone. A router that stores a string aliasing a reusable buffer can: the
// buffer is overwritten after Handler has taken its copy and before the
// bridged handler reads the value.
func TestParamsAreCopied(t *testing.T) {
	t.Parallel()

	buf := []byte("42")
	var got string
	inner := func(_ http.ResponseWriter, r *http.Request) {
		copy(buf, "99") // the router reuses its buffer
		got = r.PathValue("id")
	}
	h := fasthttpfn.Handler(inner)
	c := serve(t, func(ctx *fasthttp.RequestCtx) {
		ctx.SetUserValue("id", unsafe.String(&buf[0], len(buf)))
		h(ctx)
	})

	code, _ := do(t, c, http.MethodGet, "/", "")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "42", got)
}

// Only string values under string keys become path values.
func TestNonStringUserValuesIgnored(t *testing.T) {
	t.Parallel()

	var id, n string
	inner := func(_ http.ResponseWriter, r *http.Request) {
		id, n = r.PathValue("id"), r.PathValue("n")
	}
	h := fasthttpfn.Handler(inner)
	c := serve(t, func(ctx *fasthttp.RequestCtx) {
		ctx.SetUserValue("id", "7")
		ctx.SetUserValue("n", 5)
		ctx.SetUserValue(3, "x")
		h(ctx)
	})

	code, _ := do(t, c, http.MethodGet, "/", "")
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, "7", id)
	assert.Empty(t, n)
}

// After the bridge r.Context() is the fasthttp.RequestCtx itself.
func TestContextIsRequestCtx(t *testing.T) {
	t.Parallel()

	var isCtx bool
	var viaValue any
	inner := func(_ http.ResponseWriter, r *http.Request) {
		ctx, ok := r.Context().(*fasthttp.RequestCtx)
		isCtx = ok
		if ok {
			viaValue = ctx.UserValue("k")
		}
	}
	h := fasthttpfn.Handler(inner)
	c := serve(t, func(ctx *fasthttp.RequestCtx) {
		ctx.SetUserValue("k", "v")
		h(ctx)
	})

	code, _ := do(t, c, http.MethodGet, "/", "")
	require.Equal(t, http.StatusOK, code)
	assert.True(t, isCtx)
	assert.Equal(t, "v", viaValue)
}
