package httpfn_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"

	"github.com/Mi7teR/httpfn"
	"github.com/Mi7teR/httpfn/apperr"
	"github.com/Mi7teR/httpfn/response"
)

type createOrder struct {
	ID     uint64 `path:"id"`
	Amount int    `          json:"amount" validate:"required,gte=1"`
}

func Example() {
	eps := httpfn.New(httpfn.NewValidator(), nil)
	create := func(_ context.Context, req *createOrder) (response.Response, error) {
		return response.JSON{Status: http.StatusCreated, Data: map[string]any{"id": req.ID, "amount": req.Amount}}, nil
	}

	mux := http.NewServeMux()
	mux.Handle("POST /orders/{id}", httpfn.Wrap(eps, create))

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
	eps := httpfn.New(httpfn.NewValidator(), nil)
	export := func(context.Context, *struct{}) (response.Response, error) {
		return CSV{Rows: [][]string{{"id", "amount"}, {"1", "25"}}}, nil
	}

	w := httptest.NewRecorder()
	httpfn.Wrap(eps, export)(w, httptest.NewRequest(http.MethodGet, "/orders.csv", nil))

	fmt.Println(w.Header().Get("Content-Type"))
	fmt.Print(w.Body.String())
	// Output:
	// text/csv
	// id,amount
	// 1,25
}

// order is what the store keeps.
type order struct {
	ID       uint64 `json:"id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
}

// placeOrder is the request of POST /orders/{id}.
type placeOrder struct {
	ID       uint64 `path:"id"`
	Amount   int    `          json:"amount"   validate:"required,gte=1"`
	Currency string `          json:"currency" validate:"required,len=3"`
}

// Validate checks a business rule that struct tags cannot express.
func (r *placeOrder) Validate() error {
	if r.Amount > 1_000_000 {
		return apperr.New(apperr.KindRejected, "amount_too_large", "amount is over 1000000")
	}
	return nil
}

// findOrder is the request of GET /orders/{id}.
type findOrder struct {
	ID uint64 `path:"id"`
}

// orderCreated is a custom response: 201 with a Location header and the order as JSON.
type orderCreated struct {
	Order order
}

func (c orderCreated) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	// Build the whole body before writing anything: if this fails, nothing is sent yet
	// and httpfn answers 500 internal_error.
	body, err := json.Marshal(c.Order)
	if err != nil {
		return fmt.Errorf("marshal order: %w", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Location", "/orders/"+strconv.FormatUint(c.Order.ID, 10))
	w.WriteHeader(http.StatusCreated)
	if _, err = w.Write(body); err != nil {
		return fmt.Errorf("write order: %w", err)
	}
	return nil
}

// orders keeps orders in memory and serves them over HTTP.
type orders struct {
	mu   sync.Mutex
	byID map[uint64]order
}

func (o *orders) place(_ context.Context, req *placeOrder) (response.Response, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, ok := o.byID[req.ID]; ok {
		return nil, apperr.New(apperr.KindConflict, "order_exists", "order already exists")
	}
	ord := order{ID: req.ID, Amount: req.Amount, Currency: req.Currency}
	o.byID[ord.ID] = ord
	return orderCreated{Order: ord}, nil
}

func (o *orders) find(_ context.Context, req *findOrder) (response.Response, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	ord, ok := o.byID[req.ID]
	if !ok {
		return nil, apperr.New(apperr.KindNotFound, "order_not_found", "order not found")
	}
	return response.JSON{Data: ord}, nil
}

func Example_complete() {
	h := &orders{byID: map[uint64]order{}}
	eps := httpfn.New(httpfn.NewValidator(), nil)

	mux := http.NewServeMux()
	mux.Handle("POST /orders/{id}", httpfn.Wrap(eps, h.place))
	mux.Handle("GET /orders/{id}", httpfn.Wrap(eps, h.find))

	for _, c := range []struct{ method, target, body string }{
		{http.MethodPost, "/orders/7", `{"amount":25,"currency":"USD"}`},
		{http.MethodGet, "/orders/7", ""},
		{http.MethodPost, "/orders/7", `{"amount":25,"currency":"USD"}`},
		{http.MethodPost, "/orders/8", `{"currency":"US"}`},
		{http.MethodPost, "/orders/8", `{"amount":2000000,"currency":"USD"}`},
		{http.MethodGet, "/orders/8", ""},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(c.method, c.target, strings.NewReader(c.body)))
		fmt.Println(c.method, c.target, w.Code)
		if loc := w.Header().Get("Location"); loc != "" {
			fmt.Println("Location:", loc)
		}
		fmt.Println(w.Body.String())
	}
	// Output:
	// POST /orders/7 201
	// Location: /orders/7
	// {"id":7,"amount":25,"currency":"USD"}
	// GET /orders/7 200
	// {"id":7,"amount":25,"currency":"USD"}
	// POST /orders/7 409
	// {"error_code":"order_exists","error_message":"order already exists"}
	// POST /orders/8 400
	// {"error_code":"validation_error","error_message":"request fields are invalid","fields":[{"field":"amount","rule":"required"},{"field":"currency","rule":"len"}]}
	// POST /orders/8 422
	// {"error_code":"amount_too_large","error_message":"amount is over 1000000"}
	// GET /orders/8 404
	// {"error_code":"order_not_found","error_message":"order not found"}
}
