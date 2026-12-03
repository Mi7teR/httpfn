package chifn_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/go-chi/chi/v5"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/chifn"
	"github.com/Mi7teR/httpfn/response"
)

type getOrder struct {
	ID uint64 `json:"id" path:"id"`
}

func Example() {
	eps := httpfn.New(httpfn.NewValidator(), nil)
	get := func(_ context.Context, req *getOrder) (response.Response, error) {
		return response.JSON{Status: http.StatusOK, Data: req}, nil
	}

	r := chi.NewRouter()
	r.Get("/orders/{id}", chifn.Handler(httpfn.Wrap(eps, get)))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders/7", nil))

	fmt.Println(w.Code)
	fmt.Print(w.Body.String())
	// Output:
	// 200
	// {"id":7}
}
