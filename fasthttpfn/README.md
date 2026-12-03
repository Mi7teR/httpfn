# fasthttpfn

Adapter from [httpfn](https://github.com/Mi7teR/httpfn) handlers to [fasthttp](https://github.com/valyala/fasthttp), with [fasthttp/router](https://github.com/fasthttp/router) or any router that stores path parameters as string user values.
The handler runs through a `net/http` bridge: that is for compatibility, not speed.

```sh
go get github.com/Mi7teR/httpfn/fasthttpfn
```

```go
eps := httpfn.New(httpfn.NewValidator(), nil)

r := router.New()
r.GET("/orders/{id}", fasthttpfn.Handler(httpfn.Wrap(eps, find)))
fasthttp.ListenAndServe(":8080", r.Handler)
```

The adapter unescapes every string user value once, so bindings match `http.ServeMux`; values set by middleware that contain `%` are unescaped too. After the bridge `r.Context()` is the `*fasthttp.RequestCtx`: it is valid only until the handler returns.

See the [root README](../README.md) for the complete example and the notes on every router.
