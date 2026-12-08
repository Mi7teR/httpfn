package fasthttpfn

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"
)

// Handler adapts an http.HandlerFunc (for example the result of httpfn.Wrap)
// to a fasthttp.RequestHandler. Every user value with a string key and a
// string value (how fasthttp/router stores route parameters) is exposed
// through r.PathValue, unescaped once with url.PathUnescape (the raw value is
// kept if it is not a valid escape); other user values are ignored. The values
// are copied before the request is bridged because fasthttp may reuse the
// buffers they point into.
func Handler(h http.HandlerFunc) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		var names, values []string
		ctx.VisitUserValues(func(key []byte, value any) {
			if s, ok := value.(string); ok {
				if u, err := url.PathUnescape(s); err == nil {
					s = u
				}
				names = append(names, string(key))
				values = append(values, strings.Clone(s))
			}
		})
		inner := func(w http.ResponseWriter, r *http.Request) {
			for i, name := range names {
				r.SetPathValue(name, values[i])
			}
			h(w, r)
		}
		fasthttpadaptor.NewFastHTTPHandlerFunc(inner)(ctx)
	}
}
