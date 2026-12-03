// Package echofn adapts httpfn handlers to echo v5.
//
// echo keeps route parameters in its own context, so echofn copies them into
// r.PathValue before calling the handler:
//
//	e := echo.New()
//	e.POST("/orders/:id", echofn.Handler(httpfn.Wrap(eps, handle)))
package echofn
