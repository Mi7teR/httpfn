// Package chifn documents that httpfn works with chi v5 as is.
//
// chi v5 sets r.PathValue itself, so mount httpfn.Wrap(...) directly:
//
//	r := chi.NewRouter()
//	r.Post("/orders/{id}", httpfn.Wrap(eps, handle))
//
// This module exports nothing; it only proves the compatibility with tests.
package chifn
