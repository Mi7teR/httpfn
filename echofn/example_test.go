package echofn_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/labstack/echo/v5"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/echofn"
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

	r := echo.New()
	r.Add(http.MethodGet, "/orders/:id", echofn.Handler(httpfn.Wrap(eps, get)))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders/7", nil))

	fmt.Println(w.Code)
	fmt.Print(w.Body.String())
	// Output:
	// 200
	// {"id":7}
}
