package chifn

import (
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
)

// Handler adapts an http.HandlerFunc (for example the result of httpfn.Wrap)
// so that it sees the same path values as with http.ServeMux.
//
// chi routes on r.URL.RawPath when it is set and then hands over raw,
// still percent-encoded values. Go sets RawPath whenever the client's encoding
// differs from the canonical one, for example for %2F, %40 or lowercase hex.
// In that case, and only then, Handler unescapes every chi URL parameter once
// with url.PathUnescape (keeping the raw value if it is not a valid escape)
// and sets it with r.SetPathValue. Without RawPath chi already hands over
// decoded values, so nothing is unescaped twice.
func Handler(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if rctx := chi.RouteContext(r.Context()); rctx != nil && r.URL.RawPath != "" {
			for i, key := range rctx.URLParams.Keys {
				if v, err := url.PathUnescape(rctx.URLParams.Values[i]); err == nil {
					r.SetPathValue(key, v)
				}
			}
		}
		h(w, r)
	}
}
