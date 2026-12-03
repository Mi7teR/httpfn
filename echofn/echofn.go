package echofn

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Handler adapts an http.HandlerFunc (for example the result of httpfn.Wrap)
// to an echo.HandlerFunc. Every echo route parameter is exposed through
// r.PathValue. echo already unescapes the values, so they are passed as is.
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
