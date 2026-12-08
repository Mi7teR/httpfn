package fasthttpfn_test

import (
	"context"
	"fmt"
	"net/http"

	"github.com/fasthttp/router"
	"github.com/valyala/fasthttp"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/fasthttpfn"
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
	r := router.New()
	r.GET("/orders/{id}", fasthttpfn.Handler(httpfn.Wrap(findOrder{})))

	var ctx fasthttp.RequestCtx
	ctx.Request.SetRequestURI("/orders/7")
	r.Handler(&ctx)

	fmt.Println(ctx.Response.StatusCode())
	fmt.Print(string(ctx.Response.Body()))
	// Output:
	// 200
	// {"id":7}
}
