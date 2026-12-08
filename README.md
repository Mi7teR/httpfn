# httpfn

[![CI](https://github.com/Mi7teR/httpfn/actions/workflows/ci.yml/badge.svg)](https://github.com/Mi7teR/httpfn/actions/workflows/ci.yml)
[![coverage](https://raw.githubusercontent.com/Mi7teR/httpfn/badges/coverage.svg)](https://github.com/Mi7teR/httpfn/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Mi7teR/httpfn.svg)](https://pkg.go.dev/github.com/Mi7teR/httpfn)

Typed HTTP handlers for Go: `httpfn.Wrap` turns an `Endpoint[T]`, a value with `Validate(req *T)` and `Handle(ctx, req *T)`, into an `http.HandlerFunc` that binds the request, calls `Validate`, then `Handle`, and writes the response. One endpoint value serves all requests concurrently, so it holds dependencies only.

```sh
go get github.com/Mi7teR/httpfn
```

Requires Go 1.27.3 or newer.

## Example

A complete program: an in-memory order service with a request type bound from the path and the JSON body, checks and a business rule in `Validate`, a custom response type, and endpoints that return `*apperr.Error`.

```go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/apperr"
	"github.com/Mi7teR/httpfn/response"
)

// order is what the store keeps.
type order struct {
	ID       uint64 `json:"id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
}

// placeOrder is the request of POST /orders/{id}.
type placeOrder struct {
	ID       uint64 `path:"id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
}

// orderByID is the request of GET /orders/{id}.
type orderByID struct {
	ID uint64 `path:"id"`
}

// orderCreated is a custom response: 201 with a Location header and the order as JSON.
type orderCreated struct {
	Order order
}

func (c orderCreated) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	// Build the whole body before writing anything: if this fails, nothing is sent yet
	// and httpfn answers 500 internal_error.
	body, err := json.Marshal(c.Order)
	if err != nil {
		return fmt.Errorf("marshal order: %w", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Location", "/orders/"+strconv.FormatUint(c.Order.ID, 10))
	w.WriteHeader(http.StatusCreated)
	if _, err = w.Write(body); err != nil {
		return fmt.Errorf("write order: %w", err)
	}
	return nil
}

// orders keeps orders in memory.
type orders struct {
	mu   sync.Mutex
	byID map[uint64]order
}

// createOrder is the endpoint of POST /orders/{id}; its dependency is the store.
type createOrder struct {
	store *orders
}

// Validate checks the fields, then a business rule that answers with its own status.
func (*createOrder) Validate(req *placeOrder) error {
	if req.Amount < 1 {
		return errors.New("amount must be at least 1")
	}
	if len(req.Currency) != 3 {
		return errors.New("currency must be 3 letters")
	}
	if req.Amount > 1_000_000 {
		return apperr.New(apperr.KindRejected, "amount_too_large", "amount is over 1000000")
	}
	return nil
}

func (c *createOrder) Handle(_ context.Context, req *placeOrder) (response.Response, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	if _, ok := c.store.byID[req.ID]; ok {
		return nil, apperr.New(apperr.KindConflict, "order_exists", "order already exists")
	}
	ord := order{ID: req.ID, Amount: req.Amount, Currency: req.Currency}
	c.store.byID[ord.ID] = ord
	return orderCreated{Order: ord}, nil
}

// findOrder is the endpoint of GET /orders/{id}; its dependency is the store.
type findOrder struct {
	store *orders
}

func (*findOrder) Validate(*orderByID) error { return nil }

func (g *findOrder) Handle(_ context.Context, req *orderByID) (response.Response, error) {
	g.store.mu.Lock()
	defer g.store.mu.Unlock()
	ord, ok := g.store.byID[req.ID]
	if !ok {
		return nil, apperr.New(apperr.KindNotFound, "order_not_found", "order not found")
	}
	return response.JSON{Data: ord}, nil
}

func main() {
	store := &orders{byID: map[uint64]order{}}

	mux := http.NewServeMux()
	mux.Handle("POST /orders/{id}", httpfn.Wrap(&createOrder{store: store}))
	mux.Handle("GET /orders/{id}", httpfn.Wrap(&findOrder{store: store}))

	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

Requests and what they get back (the same code runs as `Example_complete` in [example_test.go](example_test.go)):

```text
POST /orders/7 201
Location: /orders/7
{"id":7,"amount":25,"currency":"USD"}
GET /orders/7 200
{"id":7,"amount":25,"currency":"USD"}
POST /orders/7 409
{"error_code":"order_exists","error_message":"order already exists"}
POST /orders/8 400
{"error_code":"validation_error","error_message":"amount must be at least 1"}
POST /orders/8 422
{"error_code":"amount_too_large","error_message":"amount is over 1000000"}
GET /orders/8 404
{"error_code":"order_not_found","error_message":"order not found"}
```

The requests are `POST /orders/7` with `{"amount":25,"currency":"USD"}` (twice), `GET /orders/7`, `POST /orders/8` with `{"currency":"US"}`, `POST /orders/8` with `{"amount":2000000,"currency":"USD"}` and `GET /orders/8`.

With curl, pass `-H 'Content-Type: application/json'`: `-d` alone sends a form content type, and the body is then read as a form. An endpoint that returns a nil response answers `204`.

## Binding and validation

Request fields come from struct tags:

| Tag        | Source                                              |
|------------|-----------------------------------------------------|
| `path`     | `ServeMux` path value, e.g. `{id}`                  |
| `form`     | query string, URL-encoded or multipart form body    |
| `json`     | JSON body                                           |

A body is read only for `POST`, `PUT` and `PATCH`. A `Content-Type` of `multipart/form-data` or `application/x-www-form-urlencoded` is read as a form; any other body is read as JSON. Body values override query values, and path values override both. A `path` field is a string or any integer type (`int`, `int8`…`int64`, `uint`, `uint8`…`uint64`); a value out of the field's range answers `400 invalid_request`. Unexported fields are never bound. The request type must be a struct: `Wrap` panics at startup otherwise.

Validation is the endpoint's job: write the checks in `Validate`, as plain `if`s or with any validator library you like. `Wrap` binds only the tags above and enforces nothing itself. `Handle` is not called after a `Validate` error. A plain error from `Validate` is answered as `400 validation_error` with the error text as the message. An `*apperr.Error` is answered as is, and its kind picks the status: `createOrder` answers `422 amount_too_large` because of `KindRejected`; use `KindInvalid` for a `400`.

## Errors

Endpoints return `*apperr.Error` (`apperr.New(kind, code, message)` or `apperr.Wrap(kind, code, message, cause)`). The kind picks the HTTP status, `code` and `message` go to the client, the cause goes only to logs. Any other error from `Handle` becomes `500 internal_error`; from `Validate`, `400 validation_error` (below).

| Kind               | Status |
|--------------------|--------|
| `KindInternal`     | 500    |
| `KindInvalid`      | 400    |
| `KindUnauthorized` | 401    |
| `KindForbidden`    | 403    |
| `KindNotFound`     | 404    |
| `KindConflict`     | 409    |
| `KindRejected`     | 422    |
| `KindUpstream`     | 502    |
| `KindTimeout`      | 504    |

Every error response has the same body:

```json
{"error_code": "order_not_found", "error_message": "order not found"}
```

A request that cannot be parsed is answered `400 invalid_request`, and a body over the [`http.MaxBytesHandler`](https://pkg.go.dev/net/http#MaxBytesHandler) cap `413 request_too_large`. A plain error from `Validate` is answered `400 validation_error` with the error text as `error_message`:

```json
{"error_code": "validation_error", "error_message": "amount must be at least 1"}
```

An error from `Validate` or `Handle` that implements `response.Response` (directly or wrapped) is written as the response, before any other error rule. It is how an endpoint answers with its own error format, for example a validation error body from a validator of its choice:

```go
type FieldErrors map[string]string

func (e FieldErrors) Error() string { return "invalid fields" }

func (e FieldErrors) WriteTo(w http.ResponseWriter, r *http.Request) error {
	return response.JSON{Status: http.StatusUnprocessableEntity, Data: map[string]any{"fields": e}}.WriteTo(w, r)
}
```

Such an error is logged as a rejection; give it an `ErrorCode() string` method to add `error_code` to that log line.

Failures are logged through `slog.Default()`. Code that writes its own error responses can call `httpfn.LogFailure(ctx, err)` to log them the same way.

## Responses

[`response`](https://pkg.go.dev/github.com/Mi7teR/httpfn/response) provides `JSON`, `Text`, `XML`, `Raw`, `Template`, `File` and `Redirect`; `Error` writes the error responses above. Any type with `WriteTo(http.ResponseWriter, *http.Request) error` is a `response.Response`, so custom formats need no extra code; `orderCreated` in the example above is one.

A custom `WriteTo` should build the whole body before it writes anything, as the built-in responses do. If it fails before the first write, the client gets `500 internal_error`; if it fails after, the status and part of the body are already sent, so the failure is only logged.

## Routers

`httpfn.Wrap` returns an `http.HandlerFunc` and reads path values with `r.PathValue`, so it works with `http.ServeMux` as is. chi sets `r.PathValue` too, so it needs no adapter; the other routers keep path parameters in their own context, and a small adapter module per router fixes that. Each adapter is a separate module, so the core pulls in no router dependency.

| Router | Module | Install |
|---|---|---|
| [chi](https://github.com/go-chi/chi) v5.1.0+ | none, mount `httpfn.Wrap` directly | |
| [gin](https://github.com/gin-gonic/gin) | [`ginfn`](ginfn) | `go get github.com/Mi7teR/httpfn/ginfn` |
| [echo](https://github.com/labstack/echo) v5 | [`echofn`](echofn) | `go get github.com/Mi7teR/httpfn/echofn` |
| [fasthttp](https://github.com/valyala/fasthttp) + [fasthttp/router](https://github.com/fasthttp/router) | [`fasthttpfn`](fasthttpfn) | `go get github.com/Mi7teR/httpfn/fasthttpfn` |
| [fiber](https://github.com/gofiber/fiber) v3 | [`fiberfn`](fiberfn) | `go get github.com/Mi7teR/httpfn/fiberfn` |

fasthttp and fiber run the handler through a `net/http` bridge: that is for compatibility, not speed.

Each program below serves `GET /orders/{id}` with the same endpoint. A path value is bound as `http.ServeMux` binds it, `/items/a%20b` gives `a b`, unless a note says otherwise.

### chi

```go
package main

import (
	"context"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/response"
)

type getOrder struct {
	ID uint64 `path:"id"`
}

// findOrder is the endpoint of GET /orders/{id}; it has no dependencies.
type findOrder struct{}

func (findOrder) Validate(*getOrder) error { return nil }

func (findOrder) Handle(_ context.Context, req *getOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	r := chi.NewRouter()
	r.Get("/orders/{id}", httpfn.Wrap(findOrder{}))

	log.Fatal(http.ListenAndServe(":8080", r))
}
```

Use chi v5.1.0 or newer, the first release that sets `r.PathValue`; there is no adapter, mount `httpfn.Wrap` directly. chi decodes path values like `http.ServeMux` (`/items/a%20b` gives `a b`) unless the request path uses an encoding Go would not produce itself, for example `%2F`, `%40` from `encodeURIComponent` or lowercase hex. Then `r.URL.RawPath` is set, chi routes on it, and every path value of that request arrives percent-encoded: `/items/user%40x.com` binds `user%40x.com`, `/items/a%2Fb` binds `a%2Fb`. If a handler needs the decoded text, it can `url.PathUnescape` such fields itself.

### gin

```go
package main

import (
	"context"
	"log"

	"github.com/gin-gonic/gin"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/ginfn"
	"github.com/Mi7teR/httpfn/response"
)

type getOrder struct {
	ID uint64 `path:"id"`
}

// findOrder is the endpoint of GET /orders/{id}; it has no dependencies.
type findOrder struct{}

func (findOrder) Validate(*getOrder) error { return nil }

func (findOrder) Handle(_ context.Context, req *getOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	r := gin.New()
	r.GET("/orders/:id", ginfn.Handler(httpfn.Wrap(findOrder{})))

	log.Fatal(r.Run(":8080"))
}
```

gin decodes `%2F` before matching routes, so `/items/a%2Fb` does not match `/items/:name` and is answered `404`.

### echo

```go
package main

import (
	"context"
	"log"

	"github.com/labstack/echo/v5"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/echofn"
	"github.com/Mi7teR/httpfn/response"
)

type getOrder struct {
	ID uint64 `path:"id"`
}

// findOrder is the endpoint of GET /orders/{id}; it has no dependencies.
type findOrder struct{}

func (findOrder) Validate(*getOrder) error { return nil }

func (findOrder) Handle(_ context.Context, req *getOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	e := echo.NewWithConfig(echo.Config{
		Router: echo.NewRouter(echo.RouterConfig{UnescapePathParamValues: true}),
	})
	e.GET("/orders/:id", echofn.Handler(httpfn.Wrap(findOrder{})))

	log.Fatal(e.Start(":8080"))
}
```

Build the router with `UnescapePathParamValues: true` as above. Without it echo hands over raw, still percent-encoded values whenever the request's raw path differs from Go's canonical encoding, for example `/items/user%40x.com` or `/items/a%2Fb`.

### fasthttp

```go
package main

import (
	"context"
	"log"

	"github.com/fasthttp/router"
	"github.com/valyala/fasthttp"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/fasthttpfn"
	"github.com/Mi7teR/httpfn/response"
)

type getOrder struct {
	ID uint64 `path:"id"`
}

// findOrder is the endpoint of GET /orders/{id}; it has no dependencies.
type findOrder struct{}

func (findOrder) Validate(*getOrder) error { return nil }

func (findOrder) Handle(_ context.Context, req *getOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	r := router.New()
	r.GET("/orders/{id}", fasthttpfn.Handler(httpfn.Wrap(findOrder{})))

	log.Fatal(fasthttp.ListenAndServe(":8080", r.Handler))
}
```

The adapter unescapes every string user value once, so values set by middleware that contain `%` are unescaped too. After the bridge `r.Context()` is the `*fasthttp.RequestCtx`: it is valid only until the handler returns, and its `Done` channel closes on server shutdown, not when the client disconnects.

### fiber

```go
package main

import (
	"context"
	"log"

	"github.com/gofiber/fiber/v3"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/fiberfn"
	"github.com/Mi7teR/httpfn/response"
)

type getOrder struct {
	ID uint64 `path:"id"`
}

// findOrder is the endpoint of GET /orders/{id}; it has no dependencies.
type findOrder struct{}

func (findOrder) Validate(*getOrder) error { return nil }

func (findOrder) Handle(_ context.Context, req *getOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/orders/:id", fiberfn.Handler(httpfn.Wrap(findOrder{})))

	log.Fatal(app.Listen(":8080"))
}
```

Build the app with `UnescapePath: true` as above. Without it fiber hands over raw values for escapes such as `%20`. An encoded slash (`/items/a%2Fb`) is answered `404` either way. After the bridge `r.Context()` is the `*fasthttp.RequestCtx`, not the context set with `c.SetContext`: it is valid only until the handler returns, and its `Done` channel closes on server shutdown, not when the client disconnects.

## Security

- Parse errors never quote the input, so logging them cannot leak request data.
- The request body is read in full. Wrap the handler with [`http.MaxBytesHandler`](https://pkg.go.dev/net/http#MaxBytesHandler) to limit its size; a body over the limit is answered `413 request_too_large`.

## License

[MIT](LICENSE)
