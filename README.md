# endpoint

[![CI](https://github.com/Mi7teR/endpoint/actions/workflows/ci.yml/badge.svg)](https://github.com/Mi7teR/endpoint/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Mi7teR/endpoint.svg)](https://pkg.go.dev/github.com/Mi7teR/endpoint)

Typed HTTP handlers for Go: `endpoint.Wrap` turns `func(ctx, *T) (response.Response, error)` into an `http.HandlerFunc` that binds the request, validates it, calls your function and writes the response.

```sh
go get github.com/Mi7teR/endpoint
```

Requires Go 1.27.3 or newer.

## Example

```go
import (
	"context"
	"net/http"

	"github.com/Mi7teR/endpoint"
	"github.com/Mi7teR/endpoint/response"
)

type createOrder struct {
	ID     uint64 `path:"id"`
	Amount int    `json:"amount" validate:"required,gte=1"`
}

eps := endpoint.New(endpoint.NewValidator(), nil) // nil logger means slog.Default()
create := func(_ context.Context, req *createOrder) (response.Response, error) {
	return response.JSON{Status: http.StatusCreated, Data: map[string]any{"id": req.ID, "amount": req.Amount}}, nil
}

mux := http.NewServeMux()
mux.Handle("POST /orders/{id}", endpoint.Wrap(eps, create))
```

`POST /orders/7` with body `{"amount":25}` answers `201` with `{"amount":25,"id":7}`. A handler that returns a nil response answers `204`.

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

For checks that tags cannot express, implement `Validatable`:

```go
import "github.com/Mi7teR/endpoint/apperr"

func (r *createOrder) Validate() error {
	if r.Amount > 1_000_000 {
		return apperr.New(apperr.KindRejected, "amount_too_large", "amount is too large")
	}
	return nil
}
```

A plain error from `Validate` is answered as `400 validation_error` with the error text as the message. An `*apperr.Error` is answered as is, and its kind picks the status: the example above answers `422 amount_too_large` because of `KindRejected`; use `KindInvalid` for a `400`.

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

[`response`](https://pkg.go.dev/github.com/Mi7teR/endpoint/response) provides `JSON`, `Text`, `XML`, `Raw`, `Template`, `File` and `Redirect`; `Error` and `Validation` write the error responses above. Any type with `WriteTo(http.ResponseWriter, *http.Request) error` is a `response.Response`, so custom formats need no extra code.

A custom `WriteTo` should build the whole body before it writes anything, as the built-in responses do. If it fails before the first write, the client gets `500 internal_error`; if it fails after, the status and part of the body are already sent, so the failure is only logged.

## Security

- Parse errors never quote the input, so logging them cannot leak request data.
- The request body is read in full. Wrap the handler with [`http.MaxBytesHandler`](https://pkg.go.dev/net/http#MaxBytesHandler) to limit its size; a body over the limit is answered `413 request_too_large`.

## License

[MIT](LICENSE)
