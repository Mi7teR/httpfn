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
// other type are ignored. fasthttp/router stores parameters percent-encoded;
// Handler unescapes each value once, so bindings match http.ServeMux
// (/items/a%20b binds "a b", /items/a%2Fb binds "a/b", /items/a%2520b binds
// "a%20b"). Every string user value is treated as a raw path segment, so string
// values set by middleware that contain % are unescaped too. An invalid escape
// such as a%zzb is answered with 500 by fasthttpadaptor before the adapter runs.
//
// After the bridge r.Context() is the *fasthttp.RequestCtx itself: it is only
// valid until the handler returns, and its Done channel closes on server
// shutdown, not when the client disconnects.
package fasthttpfn
