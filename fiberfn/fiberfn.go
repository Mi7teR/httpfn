package fiberfn

import (
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
)

// Handler adapts an http.HandlerFunc (for example the result of httpfn.Wrap)
// to a fiber.Handler. Every fiber route parameter is exposed through
// r.PathValue exactly as fiber reports it; the adapter never unescapes, so it
// cannot double-decode. By default fiber keeps escapes other than unreserved
// characters encoded (/items/a%20b gives "a%20b"); build the app with
// fiber.Config{UnescapePath: true} to get the same values as http.ServeMux.
// The parameters are copied before the request is bridged because fiber may
// reuse the buffers they point into.
func Handler(h http.HandlerFunc) fiber.Handler {
	return func(c fiber.Ctx) error {
		names := c.Route().Params
		values := make([]string, len(names))
		for i, name := range names {
			values[i] = strings.Clone(c.Params(name))
		}
		inner := func(w http.ResponseWriter, r *http.Request) {
			for i, name := range names {
				r.SetPathValue(name, values[i])
			}
			h(w, r)
		}
		return adaptor.HTTPHandlerFunc(inner)(c)
	}
}
