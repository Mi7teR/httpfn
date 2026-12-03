// Package chifn adapts httpfn handlers to chi v5 (v5.1.0 or newer).
//
// chi sets r.PathValue itself, but it routes on r.URL.RawPath whenever that is
// set and then hands over raw, still percent-encoded values. Go sets RawPath
// when the client's encoding differs from the canonical one, for example
// /items/a%2Fb or /items/user%40x.com, and then every parameter of that
// request stays encoded, unlike http.ServeMux. Handler unescapes them once in
// exactly that case:
//
//	r := chi.NewRouter()
//	r.Post("/orders/{id}", chifn.Handler(httpfn.Wrap(eps, handle)))
package chifn
