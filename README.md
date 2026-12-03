# httpfn

[![CI](https://github.com/Mi7teR/httpfn/actions/workflows/ci.yml/badge.svg)](https://github.com/Mi7teR/httpfn/actions/workflows/ci.yml)
[![coverage](https://raw.githubusercontent.com/Mi7teR/httpfn/badges/coverage.svg)](https://github.com/Mi7teR/httpfn/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Mi7teR/httpfn.svg)](https://pkg.go.dev/github.com/Mi7teR/httpfn)

Typed HTTP handlers for Go: `httpfn.Wrap` turns `func(ctx, *T) (response.Response, error)` into an `http.HandlerFunc` that binds the request, validates it, calls your function and writes the response.

```sh
go get github.com/Mi7teR/httpfn
```

Requires Go 1.27.3 or newer.

## Example

A complete program: an in-memory order service with a request type bound from the path and the JSON body, a business rule in `Validate`, a custom response type, and handlers that return `*apperr.Error`.

```go
package main

import (
	"context"
	"encoding/json"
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
	Amount   int    `json:"amount"   validate:"required,gte=1"`
	Currency string `json:"currency" validate:"required,len=3"`
}

// Validate checks a business rule that struct tags cannot express.
func (r *placeOrder) Validate() error {
	if r.Amount > 1_000_000 {
		return apperr.New(apperr.KindRejected, "amount_too_large", "amount is over 1000000")
	}
	return nil
}

// findOrder is the request of GET /orders/{id}.
type findOrder struct {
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

// orders keeps orders in memory and serves them over HTTP.
type orders struct {
	mu   sync.Mutex
	byID map[uint64]order
}

func (o *orders) place(_ context.Context, req *placeOrder) (response.Response, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, ok := o.byID[req.ID]; ok {
		return nil, apperr.New(apperr.KindConflict, "order_exists", "order already exists")
	}
	ord := order{ID: req.ID, Amount: req.Amount, Currency: req.Currency}
	o.byID[ord.ID] = ord
	return orderCreated{Order: ord}, nil
}

func (o *orders) find(_ context.Context, req *findOrder) (response.Response, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	ord, ok := o.byID[req.ID]
	if !ok {
		return nil, apperr.New(apperr.KindNotFound, "order_not_found", "order not found")
	}
	return response.JSON{Data: ord}, nil
}

func main() {
	h := &orders{byID: map[uint64]order{}}
	eps := httpfn.New(httpfn.NewValidator(), nil) // nil logger means slog.Default()

	mux := http.NewServeMux()
	mux.Handle("POST /orders/{id}", httpfn.Wrap(eps, h.place))
	mux.Handle("GET /orders/{id}", httpfn.Wrap(eps, h.find))

	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

Requests and what they get back (the same code runs as `Example_complete` in [example_test.go](example_test.go)):

```text
POST /orders/7 {"amount":25,"currency":"USD"}
201 Location: /orders/7
{"id":7,"amount":25,"currency":"USD"}

GET /orders/7
200
{"id":7,"amount":25,"currency":"USD"}

POST /orders/7 {"amount":25,"currency":"USD"}
409
{"error_code":"order_exists","error_message":"order already exists"}

POST /orders/8 {"currency":"US"}
400
{"error_code":"validation_error","error_message":"request fields are invalid","fields":[{"field":"amount","rule":"required"},{"field":"currency","rule":"len"}]}

POST /orders/8 {"amount":2000000,"currency":"USD"}
422
{"error_code":"amount_too_large","error_message":"amount is over 1000000"}

GET /orders/8
404
{"error_code":"order_not_found","error_message":"order not found"}
```

With curl, pass `-H 'Content-Type: application/json'`: `-d` alone sends a form content type, and the body is then read as a form. A handler that returns a nil response answers `204`.

## Binding and validation

Request fields come from struct tags:

| Tag        | Source                                              |
|------------|-----------------------------------------------------|
| `path`     | `ServeMux` path value, e.g. `{id}`                  |
| `form`     | query string, URL-encoded or multipart form body    |
| `json`     | JSON body                                           |
| `validate` | rules of [go-playground/validator](https://github.com/go-playground/validator), checked after binding |

A body is read only for `POST`, `PUT` and `PATCH`. A `Content-Type` of `multipart/form-data` or `application/x-www-form-urlencoded` is read as a form; any other body is read as JSON. Body values override query values, and path values override both. A `path` field is a string or any integer type (`int`, `int8`…`int64`, `uint`, `uint8`…`uint64`); a value out of the field's range answers `400 invalid_request`. Unexported fields are never bound. The request type must be a struct: `Wrap` panics at startup otherwise.

Validation errors name fields by their `path`, `form` or `json` tag.

For checks that tags cannot express, implement `Validatable`, as `placeOrder` does in the example above.

A plain error from `Validate` is answered as `400 validation_error` with the error text as the message. An `*apperr.Error` is answered as is, and its kind picks the status: `placeOrder` answers `422 amount_too_large` because of `KindRejected`; use `KindInvalid` for a `400`.

## Errors

Handlers return `*apperr.Error` (`apperr.New(kind, code, message)` or `apperr.Wrap(kind, code, message, cause)`). The kind picks the HTTP status, `code` and `message` go to the client, the cause goes only to logs. Any other error becomes `500 internal_error`.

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

A request that cannot be parsed is answered `400 invalid_request`. A request that fails validation lists the failed fields:

```json
{
  "error_code": "validation_error",
  "error_message": "request fields are invalid",
  "fields": [{"field": "amount", "rule": "required"}]
}
```

## Responses

[`response`](https://pkg.go.dev/github.com/Mi7teR/httpfn/response) provides `JSON`, `Text`, `XML`, `Raw`, `Template`, `File` and `Redirect`; `Error` and `Validation` write the error responses above. Any type with `WriteTo(http.ResponseWriter, *http.Request) error` is a `response.Response`, so custom formats need no extra code; `orderCreated` in the example above is one.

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

Each program below serves `GET /orders/{id}` with the same handler. A path value is bound as `http.ServeMux` binds it, `/items/a%20b` gives `a b`, unless a note says otherwise.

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

type findOrder struct {
	ID uint64 `path:"id"`
}

func find(_ context.Context, req *findOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	eps := httpfn.New(httpfn.NewValidator(), nil)

	r := chi.NewRouter()
	r.Get("/orders/{id}", httpfn.Wrap(eps, find))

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

type findOrder struct {
	ID uint64 `path:"id"`
}

func find(_ context.Context, req *findOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	eps := httpfn.New(httpfn.NewValidator(), nil)

	r := gin.New()
	r.GET("/orders/:id", ginfn.Handler(httpfn.Wrap(eps, find)))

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

type findOrder struct {
	ID uint64 `path:"id"`
}

func find(_ context.Context, req *findOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	eps := httpfn.New(httpfn.NewValidator(), nil)

	e := echo.NewWithConfig(echo.Config{
		Router: echo.NewRouter(echo.RouterConfig{UnescapePathParamValues: true}),
	})
	e.GET("/orders/:id", echofn.Handler(httpfn.Wrap(eps, find)))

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

type findOrder struct {
	ID uint64 `path:"id"`
}

func find(_ context.Context, req *findOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	eps := httpfn.New(httpfn.NewValidator(), nil)

	r := router.New()
	r.GET("/orders/{id}", fasthttpfn.Handler(httpfn.Wrap(eps, find)))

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

type findOrder struct {
	ID uint64 `path:"id"`
}

func find(_ context.Context, req *findOrder) (response.Response, error) {
	return response.JSON{Data: map[string]uint64{"id": req.ID}}, nil
}

func main() {
	eps := httpfn.New(httpfn.NewValidator(), nil)

	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/orders/:id", fiberfn.Handler(httpfn.Wrap(eps, find)))

	log.Fatal(app.Listen(":8080"))
}
```

Build the app with `UnescapePath: true` as above. Without it fiber hands over raw values for escapes such as `%20`. An encoded slash (`/items/a%2Fb`) is answered `404` either way. After the bridge `r.Context()` is the `*fasthttp.RequestCtx`, not the context set with `c.SetContext`: it is valid only until the handler returns, and its `Done` channel closes on server shutdown, not when the client disconnects.

## Security

- Parse errors never quote the input, so logging them cannot leak request data.
- The request body is read in full. Wrap the handler with [`http.MaxBytesHandler`](https://pkg.go.dev/net/http#MaxBytesHandler) to limit its size; a body over the limit is answered `413 request_too_large`.

## License

[MIT](LICENSE)
