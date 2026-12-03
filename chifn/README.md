# chifn

httpfn works with [chi](https://github.com/go-chi/chi) v5 as is: chi sets `r.PathValue`, so mount `httpfn.Wrap` directly.
This module exports nothing; it only holds the tests that prove the compatibility.

```sh
go get github.com/go-chi/chi/v5
```

```go
eps := httpfn.New(httpfn.NewValidator(), nil)

r := chi.NewRouter()
r.Get("/orders/{id}", httpfn.Wrap(eps, find))
http.ListenAndServe(":8080", r)
```

chi passes an encoded slash through undecoded: `/items/a%2Fb` binds `a%2Fb`, where `http.ServeMux` binds `a/b`.

See the [root README](../README.md) for the complete example and the notes on every router.
