# echofn

Adapter from [httpfn](https://github.com/Mi7teR/httpfn) handlers to [echo](https://github.com/labstack/echo) v5.
echo keeps route parameters in its own context; `echofn.Handler` copies them into `r.PathValue`.

```sh
go get github.com/Mi7teR/httpfn/echofn
```

```go
eps := httpfn.New(httpfn.NewValidator(), nil)

e := echo.NewWithConfig(echo.Config{Router: echo.NewRouter(echo.RouterConfig{UnescapePathParamValues: true})})
e.GET("/orders/:id", echofn.Handler(httpfn.Wrap(eps, find)))
e.Start(":8080")
```

Build the router with `UnescapePathParamValues: true` as above. Without it echo hands over raw, still percent-encoded values whenever the request's raw path differs from Go's canonical encoding, for example `/items/user%40x.com` or `/items/a%2Fb`, unlike `http.ServeMux`.

See the [root README](../README.md) for the complete example and the notes on every router.
