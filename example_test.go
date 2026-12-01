package endpoint_test

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/Mi7teR/endpoint"
	"github.com/Mi7teR/endpoint/response"
)

type createOrder struct {
	ID     uint64 `path:"id"`
	Amount int    `          json:"amount" validate:"required,gte=1"`
}

func Example() {
	eps := endpoint.New(endpoint.NewValidator(), nil)
	create := func(_ context.Context, req *createOrder) (response.Response, error) {
		return response.JSON{Status: http.StatusCreated, Data: map[string]any{"id": req.ID, "amount": req.Amount}}, nil
	}

	mux := http.NewServeMux()
	mux.Handle("POST /orders/{id}", endpoint.Wrap(eps, create))

	r := httptest.NewRequest(http.MethodPost, "/orders/7", strings.NewReader(`{"amount":25}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	fmt.Println(w.Code)
	fmt.Print(w.Body.String())
	// Output:
	// 201
	// {"amount":25,"id":7}
}

// CSV is a custom response: any type with WriteTo is a response.Response.
type CSV struct {
	Rows [][]string
}

func (c CSV) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Content-Type", "text/csv")
	return csv.NewWriter(w).WriteAll(c.Rows)
}

func Example_customResponse() {
	eps := endpoint.New(endpoint.NewValidator(), nil)
	export := func(context.Context, *struct{}) (response.Response, error) {
		return CSV{Rows: [][]string{{"id", "amount"}, {"1", "25"}}}, nil
	}

	w := httptest.NewRecorder()
	endpoint.Wrap(eps, export)(w, httptest.NewRequest(http.MethodGet, "/orders.csv", nil))

	fmt.Println(w.Header().Get("Content-Type"))
	fmt.Print(w.Body.String())
	// Output:
	// text/csv
	// id,amount
	// 1,25
}
