package fiberfn_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/gofiber/fiber/v3"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/fiberfn"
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

	app := fiber.New()
	app.Get("/orders/:id", fiberfn.Handler(httpfn.Wrap(eps, get)))

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/orders/7", nil))
	if err != nil {
		fmt.Println(err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	fmt.Println(resp.StatusCode)
	fmt.Print(string(body))
	// Output:
	// 200
	// {"id":7}
}
