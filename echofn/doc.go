// Package echofn adapts httpfn handlers to echo v5.
//
// echo keeps route parameters in its own context, so echofn copies them into
// r.PathValue before calling the handler:
//
//	e := echo.NewWithConfig(echo.Config{
//		Router: echo.NewRouter(echo.RouterConfig{UnescapePathParamValues: true}),
//	})
//	e.POST("/orders/:id", echofn.Handler(httpfn.Wrap(eps, handle)))
//
// Build the router with UnescapePathParamValues: true. Without it echo returns
// raw (still percent-encoded) values for paths with an encoded slash such as
// /items/a%2Fb, unlike http.ServeMux.
package echofn
