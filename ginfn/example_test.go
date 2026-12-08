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

// findOrder is the endpoint of GET /orders/{id}; it has no dependencies.
type findOrder struct{}

func (findOrder) Validate(*getOrder) error { return nil }

func (findOrder) Handle(_ context.Context, req *getOrder) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func Example() {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.GET("/orders/:id", ginfn.Handler(httpfn.Wrap(findOrder{})))

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/orders/7", nil))

	fmt.Println(w.Code)
	fmt.Print(w.Body.String())
	// Output:
	// 200
	// {"id":7}
}
