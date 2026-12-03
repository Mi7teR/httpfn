package echofn

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Handler adapts an http.HandlerFunc (for example the result of httpfn.Wrap)
// to an echo.HandlerFunc. Every echo route parameter is exposed through
// r.PathValue exactly as echo reports them; the adapter never unescapes, so it
// cannot double-decode. echo matches on URL.RawPath when it is set, that is
// whenever the request's raw path differs from Go's canonical encoding (for
// example %40 or an encoded slash, /items/a%2Fb), and then returns raw values
// unless the router is built with UnescapePathParamValues: true, as in
// echo.NewWithConfig(echo.Config{Router: echo.NewRouter(echo.RouterConfig{UnescapePathParamValues: true})}).
// Use that to get the same values as http.ServeMux.
// The handler always returns nil: httpfn writes the whole response, so echo's
// error handler must not write a second body.
func Handler(h http.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		for _, p := range c.PathValues() {
			r.SetPathValue(p.Name, p.Value)
		}
		h(c.Response(), r)
		return nil
	}
}
