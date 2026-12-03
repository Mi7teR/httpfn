// Package ginfn adapts httpfn handlers to gin.
//
// gin keeps route parameters in its own context, so ginfn copies them into
// r.PathValue before calling the handler:
//
//	r := gin.New()
//	r.POST("/orders/:id", ginfn.Handler(httpfn.Wrap(eps, handle)))
package ginfn
