# ginfn

Adapter from [httpfn](https://github.com/Mi7teR/httpfn) handlers to [gin](https://github.com/gin-gonic/gin).
gin keeps route parameters in its own context; `ginfn.Handler` copies them into `r.PathValue`.

```sh
go get github.com/Mi7teR/httpfn/ginfn
```

```go
eps := httpfn.New(httpfn.NewValidator(), nil)

r := gin.New()
r.GET("/orders/:id", ginfn.Handler(httpfn.Wrap(eps, find)))
r.Run(":8080")
```

gin decodes `%2F` before matching routes, so `/items/a%2Fb` does not match `/items/:name` and is answered `404`.

See the [root README](../README.md) for the complete example and the notes on every router.
