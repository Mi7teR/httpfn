package response_test

import (
	"encoding/xml"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mi7teR/endpoint/apperr"
	"github.com/Mi7teR/endpoint/response"
)

func serve(t *testing.T, resp response.Response) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	require.NoError(t, resp.WriteTo(w, httptest.NewRequest(http.MethodGet, "/", nil)))
	return w
}

func TestJSON(t *testing.T) {
	w := serve(t, response.JSON{Data: map[string]int{"a": 1}, Header: http.Header{"X-Test": {"1"}}})
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	assert.Equal(t, "1", w.Header().Get("X-Test"))
	assert.JSONEq(t, `{"a":1}`, w.Body.String())

	w = serve(t, response.JSON{Status: http.StatusCreated, Data: []int{}})
	assert.Equal(t, http.StatusCreated, w.Code)
}

func TestJSONMarshalFailureWritesNothing(t *testing.T) {
	w := httptest.NewRecorder()
	err := response.JSON{Data: make(chan int)}.WriteTo(w, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Error(t, err)
	assert.False(t, w.Flushed)
	assert.Empty(t, w.Body.String())
	assert.Empty(t, w.Header().Get("Content-Type"))
}

func TestText(t *testing.T) {
	w := serve(t, response.Text{Body: "OK"})
	assert.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, "OK", w.Body.String())
}

type xmlDoc struct {
	XMLName xml.Name `xml:"response"`
	Code    int      `xml:"code"`
}

func TestXML(t *testing.T) {
	w := serve(t, response.XML{Data: xmlDoc{Code: 0}})
	assert.Equal(t, "application/xml; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, xml.Header+"<response><code>0</code></response>", w.Body.String())
}

func TestRaw(t *testing.T) {
	w := serve(t, response.Raw{ContentType: "text/html; charset=utf-8", Body: []byte("<p>x</p>")})
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, "<p>x</p>", w.Body.String())
}

func TestTemplate(t *testing.T) {
	tmpl := template.Must(template.New("page").Parse(`<b>{{.}}</b>`))
	w := serve(t, response.Template{Tmpl: tmpl, Name: "page", Data: "<x>"})
	assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, "<b>&lt;x&gt;</b>", w.Body.String())
}

func TestTemplateFailureWritesNothing(t *testing.T) {
	tmpl := template.Must(template.New("page").Parse(`{{.Missing}}`))
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	err := response.Template{Tmpl: tmpl, Name: "page", Data: 1}.WriteTo(w, req)
	require.Error(t, err)
	assert.Empty(t, w.Body.String())
}

func TestFile(t *testing.T) {
	w := serve(t, response.File{Name: "r.pdf", ContentType: "application/pdf", Inline: true, Data: []byte("%PDF")})
	assert.Equal(t, "application/pdf", w.Header().Get("Content-Type"))
	assert.Equal(t, `inline; filename="r.pdf"`, w.Header().Get("Content-Disposition"))
	assert.Equal(t, "4", w.Header().Get("Content-Length"))

	w = serve(t, response.File{Name: "r.pdf", ContentType: "application/pdf", Data: []byte("%PDF")})
	assert.Equal(t, `attachment; filename="r.pdf"`, w.Header().Get("Content-Disposition"))
}

func TestRedirect(t *testing.T) {
	w := serve(t, response.Redirect{URL: "https://example.com/x"})
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "https://example.com/x", w.Header().Get("Location"))

	w = serve(t, response.Redirect{URL: "/y", Status: http.StatusSeeOther})
	assert.Equal(t, http.StatusSeeOther, w.Code)
}

func TestError(t *testing.T) {
	err := apperr.Wrap(apperr.KindNotFound, "order_not_found", "order not found",
		errors.New("secret cause"))
	w := serve(t, response.Error{Err: err})
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.JSONEq(t, `{"error_code":"order_not_found","error_message":"order not found"}`,
		w.Body.String())
	assert.NotContains(t, w.Body.String(), "secret cause")

	w = serve(t, response.Error{Err: errors.New("boom")})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error_code":"internal_error","error_message":"internal error"}`,
		w.Body.String())
}

type item struct {
	Name string `json:"name" validate:"required"`
}

type order struct {
	OrderID string `json:"order_id" validate:"required"`
	Items   []item `json:"items"    validate:"dive"`
}

func TestValidation(t *testing.T) {
	v := validator.New()
	v.RegisterTagNameFunc(func(f reflect.StructField) string { return strings.Split(f.Tag.Get("json"), ",")[0] })
	err := v.Struct(order{Items: []item{{}}})
	require.Error(t, err)

	w := serve(t, response.Validation{Err: err})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.JSONEq(t, `{
		"error_code":"validation_error",
		"error_message":"request fields are invalid",
		"fields":[{"field":"order_id","rule":"required"},{"field":"items[0].name","rule":"required"}]
	}`, w.Body.String())
}

func TestStatusOf(t *testing.T) {
	tests := []struct {
		kind apperr.Kind
		want int
	}{
		{apperr.KindInternal, http.StatusInternalServerError},
		{apperr.KindInvalid, http.StatusBadRequest},
		{apperr.KindUnauthorized, http.StatusUnauthorized},
		{apperr.KindForbidden, http.StatusForbidden},
		{apperr.KindNotFound, http.StatusNotFound},
		{apperr.KindConflict, http.StatusConflict},
		{apperr.KindRejected, http.StatusUnprocessableEntity},
		{apperr.KindUpstream, http.StatusBadGateway},
		{apperr.KindTimeout, http.StatusGatewayTimeout},
		{apperr.Kind(100), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, response.StatusOf(tt.kind), "kind %d", tt.kind)
	}
}
