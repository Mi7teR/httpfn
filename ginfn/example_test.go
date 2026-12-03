package ginfn_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/ginfn"
	"github.com/Mi7teR/httpfn/response"
)

type getOrder struct {
	ID uint64 `json:"id" path:"id"`
}

func Example() {
	gin.SetMode(gin.TestMode)
	eps := httpfn.New(httpfn.NewValidator(), nil)
	get := func(_ context.Context, req *getOrder) (response.Response, error) {
		return response.JSON{Status: http.StatusOK, Data: req}, nil
	}

	r := gin.New()
	r.GET("/orders/:id", ginfn.Handler(httpfn.Wrap(eps, get)))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders/7", nil))

	fmt.Println(w.Code)
	fmt.Print(w.Body.String())
	// Output:
	// 200
	// {"id":7}
}
