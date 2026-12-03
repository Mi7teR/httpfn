# fiberfn

Adapter from [httpfn](https://github.com/Mi7teR/httpfn) handlers to [fiber](https://github.com/gofiber/fiber) v3.
The handler runs through a `net/http` bridge: that is for compatibility, not speed.

```sh
go get github.com/Mi7teR/httpfn/fiberfn
```

```go
eps := httpfn.New(httpfn.NewValidator(), nil)

app := fiber.New(fiber.Config{UnescapePath: true})
app.Get("/orders/:id", fiberfn.Handler(httpfn.Wrap(eps, find)))
app.Listen(":8080")
```

Build the app with `UnescapePath: true` as above. Without it fiber hands over raw values for escapes such as `/items/a%20b`, unlike `http.ServeMux`. An encoded slash (`/items/a%2Fb`) is answered `404` either way.

See the [root README](../README.md) for the complete example and the notes on every router.
