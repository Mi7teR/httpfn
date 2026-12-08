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

// findOrder is the endpoint of GET /orders/{id}; it has no dependencies.
type findOrder struct{}

func (findOrder) Validate(*getOrder) error { return nil }

func (findOrder) Handle(_ context.Context, req *getOrder) (response.Response, error) {
	return response.JSON{Status: http.StatusOK, Data: req}, nil
}

func Example() {
	app := fiber.New()
	app.Get("/orders/:id", fiberfn.Handler(httpfn.Wrap(findOrder{})))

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
