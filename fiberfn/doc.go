// Package fiberfn adapts httpfn handlers to fiber v3.
//
// The handler is bridged through net/http for compatibility, not speed: the
// adaptor builds a net/http request and response for every call.
//
//	app := fiber.New(fiber.Config{UnescapePath: true})
//	app.Post("/orders/:id", fiberfn.Handler(httpfn.Wrap(eps, handle)))
//
// Build the app with UnescapePath: true. Without it fiber returns raw (still
// percent-encoded) values for escapes other than unreserved characters, such
// as /items/a%20b, unlike http.ServeMux. An encoded slash (/items/a%2Fb) is
// answered with 404 either way.
//
// After the bridge r.Context() is the *fasthttp.RequestCtx itself, not the
// context set with c.SetContext, so values stored there are not visible. It is
// only valid until the handler returns, and its Done channel closes on server
// shutdown, not when the client disconnects.
package fiberfn
