package httpfn_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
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

// newOrder is the request of POST /orders/{id} in Example.
type newOrder struct {
	ID     uint64 `path:"id"`
	Amount int    `          json:"amount"`
}

// orderCreator is the endpoint of Example; it has no dependencies.
type orderCreator struct{}

func (orderCreator) Validate(req *newOrder) error {
	if req.Amount < 1 {
		return errors.New("amount must be at least 1")
	}
	return nil
}

func (orderCreator) Handle(_ context.Context, req *newOrder) (response.Response, error) {
	return response.JSON{Status: http.StatusCreated, Data: map[string]any{"id": req.ID, "amount": req.Amount}}, nil
}

func Example() {
	mux := http.NewServeMux()
	mux.Handle("POST /orders/{id}", httpfn.Wrap(orderCreator{}))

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

// exporter is the endpoint of Example_customResponse; it takes no request fields.
type exporter struct{}

func (exporter) Validate(*struct{}) error { return nil }

func (exporter) Handle(context.Context, *struct{}) (response.Response, error) {
	return CSV{Rows: [][]string{{"id", "amount"}, {"1", "25"}}}, nil
}

func Example_customResponse() {
	w := httptest.NewRecorder()
	httpfn.Wrap(exporter{})(w, httptest.NewRequest(http.MethodGet, "/orders.csv", nil))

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
	Amount   int    `          json:"amount"`
	Currency string `          json:"currency"`
}

// orderByID is the request of GET /orders/{id}.
type orderByID struct {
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

// orders keeps orders in memory.
type orders struct {
	mu   sync.Mutex
	byID map[uint64]order
}

// createOrder is the endpoint of POST /orders/{id}; its dependency is the store.
type createOrder struct {
	store *orders
}

// Validate checks the fields, then a business rule that answers with its own status.
func (*createOrder) Validate(req *placeOrder) error {
	if req.Amount < 1 {
		return errors.New("amount must be at least 1")
	}
	if len(req.Currency) != 3 {
		return errors.New("currency must be 3 letters")
	}
	if req.Amount > 1_000_000 {
		return apperr.New(apperr.KindRejected, "amount_too_large", "amount is over 1000000")
	}
	return nil
}

func (c *createOrder) Handle(_ context.Context, req *placeOrder) (response.Response, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()
	if _, ok := c.store.byID[req.ID]; ok {
		return nil, apperr.New(apperr.KindConflict, "order_exists", "order already exists")
	}
	ord := order{ID: req.ID, Amount: req.Amount, Currency: req.Currency}
	c.store.byID[ord.ID] = ord
	return orderCreated{Order: ord}, nil
}

// findOrder is the endpoint of GET /orders/{id}; its dependency is the store.
type findOrder struct {
	store *orders
}

func (*findOrder) Validate(*orderByID) error { return nil }

func (g *findOrder) Handle(_ context.Context, req *orderByID) (response.Response, error) {
	g.store.mu.Lock()
	defer g.store.mu.Unlock()
	ord, ok := g.store.byID[req.ID]
	if !ok {
		return nil, apperr.New(apperr.KindNotFound, "order_not_found", "order not found")
	}
	return response.JSON{Data: ord}, nil
}

func Example_complete() {
	store := &orders{byID: map[uint64]order{}}

	mux := http.NewServeMux()
	mux.Handle("POST /orders/{id}", httpfn.Wrap(&createOrder{store: store}))
	mux.Handle("GET /orders/{id}", httpfn.Wrap(&findOrder{store: store}))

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
	// {"error_code":"validation_error","error_message":"amount must be at least 1"}
	// POST /orders/8 422
	// {"error_code":"amount_too_large","error_message":"amount is over 1000000"}
	// GET /orders/8 404
	// {"error_code":"order_not_found","error_message":"order not found"}
}
