// Package chifn exports nothing. chi v5.1.0 or newer needs no adapter for
// httpfn: mount httpfn.Wrap directly,
//
//	r := chi.NewRouter()
//	r.Post("/orders/{id}", httpfn.Wrap(eps, handle))
//
// chi decodes path values like http.ServeMux unless the request path uses an
// encoding Go would not produce itself, for example %2F, %40 from
// encodeURIComponent or lowercase hex. Then r.URL.RawPath is set, chi routes on
// it and every path value of that request arrives percent-encoded, for example
// user%40x.com. A handler that needs the decoded text can url.PathUnescape such
// fields itself. The tests in this module pin this behaviour.
package chifn
