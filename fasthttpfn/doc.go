// Package fasthttpfn adapts httpfn handlers to fasthttp.
//
// The handler is bridged through net/http for compatibility, not speed: the
// fasthttpadaptor builds a net/http request and response for every call.
//
//	r := router.New() // github.com/fasthttp/router
//	r.POST("/orders/{id}", fasthttpfn.Handler(httpfn.Wrap(eps, handle)))
//
// It works with any router that stores route parameters as string user values
// (ctx.SetUserValue(name, value)), such as fasthttp/router. Values of any
// other type are ignored. fasthttp/router has no option to decode parameters, so
// they keep their percent-encoding: /items/a%20b binds "a%20b", unlike
// http.ServeMux. fasthttp decodes an encoded slash before routing, so
// /items/a%2Fb is answered with 404. The adapter never unescapes, so it cannot
// double-decode.
//
// After the bridge r.Context() is the *fasthttp.RequestCtx itself: it is only
// valid until the handler returns, and its Done channel closes on server
// shutdown, not when the client disconnects.
package fasthttpfn
