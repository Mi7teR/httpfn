package ginfn

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler adapts an http.HandlerFunc (for example the result of httpfn.Wrap)
// to a gin.HandlerFunc. Every gin route parameter is exposed through
// r.PathValue. gin already unescapes the values, so they are passed as is.
func Handler(h http.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, p := range c.Params {
			c.Request.SetPathValue(p.Key, p.Value)
		}
		h(c.Writer, c.Request)
	}
}
