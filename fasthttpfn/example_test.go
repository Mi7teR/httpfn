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

func Example() {
	eps := httpfn.New(httpfn.NewValidator(), nil)
	get := func(_ context.Context, req *getOrder) (response.Response, error) {
		return response.JSON{Status: http.StatusOK, Data: req}, nil
	}

	r := router.New()
	r.GET("/orders/{id}", fasthttpfn.Handler(httpfn.Wrap(eps, get)))

	var ctx fasthttp.RequestCtx
	ctx.Request.SetRequestURI("/orders/7")
	r.Handler(&ctx)

	fmt.Println(ctx.Response.StatusCode())
	fmt.Print(string(ctx.Response.Body()))
	// Output:
	// 200
	// {"id":7}
}
