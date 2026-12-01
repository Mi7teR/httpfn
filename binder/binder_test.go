package binder_test

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mi7teR/endpoint/binder"
)

type req struct {
	Token  string `path:"token"`
	ID     uint64 `path:"id"`
	Lang   string `             form:"lang"`
	Amount int    `             form:"amount" json:"amount"`
	Name   string `             form:"name"   json:"name"`
}

func withPath(r *http.Request, kv ...string) *http.Request {
	for i := 0; i+1 < len(kv); i += 2 {
		r.SetPathValue(kv[i], kv[i+1])
	}
	return r
}

func TestBindJSONQueryPath(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/x?lang=ru", strings.NewReader(`{"amount":5,"name":"a"}`))
	r.Header.Set("Content-Type", "application/json")
	r = withPath(r, "token", "tok", "id", "42")

	got, err := binder.BindRequest[req](r)
	require.NoError(t, err)
	assert.Equal(t, req{Token: "tok", ID: 42, Lang: "ru", Amount: 5, Name: "a"}, *got)
}

func TestBindEmptyBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/x", nil)
	got, err := binder.BindRequest[req](r)
	require.NoError(t, err)
	assert.Equal(t, req{}, *got)
}

func TestBindURLEncodedDecodesValues(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("name=a%20b%26c&amount=7"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got, err := binder.BindRequest[req](r)
	require.NoError(t, err)
	assert.Equal(t, "a b&c", got.Name)
	assert.Equal(t, 7, got.Amount)
}

func TestBindMultipart(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	require.NoError(t, mw.WriteField("name", "m"))
	require.NoError(t, mw.Close())
	r := httptest.NewRequest(http.MethodPost, "/x", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())

	got, err := binder.BindRequest[req](r)
	require.NoError(t, err)
	assert.Equal(t, "m", got.Name)
}

func TestBindErrors(t *testing.T) {
	tests := []struct {
		name string
		r    *http.Request
	}{
		{"broken json", func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"amount":`))
			r.Header.Set("Content-Type", "application/json")
			return r
		}()},
		{"bad query type", httptest.NewRequest(http.MethodGet, "/x?amount=abc", nil)},
		{"bad path type", withPath(httptest.NewRequest(http.MethodGet, "/x", nil), "id", "abc")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := binder.BindRequest[req](tt.r)
			require.Error(t, err)
		})
	}
}

// secret is a test value: it must never appear in an error, since errors are logged.
const secret = "s3cr3t-value-0042"

// overflow does not fit any integer type.
const overflow = "99999999999999999999999"

func TestBindErrorsDoNotEchoInput(t *testing.T) {
	type secretReq struct {
		Payload struct {
			Token string `json:"token"`
			Code  string `json:"code"`
		} `json:"payload"`
		Amount int    `json:"amount"  form:"amount"`
		ID     uint64 `                             path:"id"`
	}
	jsonReq := func(body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		return r
	}
	formReq := func(body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return r
	}
	multipartReq := func(body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
		return r
	}
	tests := []struct {
		name   string
		r      *http.Request
		quoted string // request bytes the error must not quote, besides secret and overflow
	}{
		{"json wrong type next to a secret", jsonReq(`{"payload":{"token":"` + secret + `","code":123}}`), ""},
		{"json string in a number", jsonReq(`{"amount":"` + secret + `"}`), ""},
		{"json broken after a secret", jsonReq(`{"payload":{"token":"` + secret + `"`), ""},
		{"json number overflow", jsonReq(`{"amount":` + overflow + `}`), ""},
		{"json trailing garbage", jsonReq(`{"amount":1}` + secret), ""},
		{"query", httptest.NewRequest(http.MethodGet, "/x?amount="+secret+"x", nil), ""},
		{"url-encoded body", formReq("amount=" + secret + "x"), ""},
		{"path", withPath(httptest.NewRequest(http.MethodGet, "/x", nil), "id", secret+"x"), ""},
		{"url-encoded bad escape", formReq("amount=" + secret + "%zz"), "%zz"},
		{"multipart bad header", multipartReq("--b\r\n" + secret + "\r\n\r\nv\r\n--b--\r\n"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := binder.BindRequest[secretReq](tt.r)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), secret)
			assert.NotContains(t, err.Error(), overflow)
			if tt.quoted != "" {
				assert.NotContains(t, err.Error(), tt.quoted)
			}
		})
	}
}

func TestBindExplicitFormMode(t *testing.T) {
	type jsonOnly struct {
		Name string `json:"name"`
	}
	r := httptest.NewRequest(http.MethodGet, "/x?Name=evil", nil)
	got, err := binder.BindRequest[jsonOnly](r)
	require.NoError(t, err)
	assert.Empty(t, got.Name)
}

func TestBindMultipartWithFile(t *testing.T) {
	type fileReq struct {
		File *multipart.FileHeader `form:"file"`
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "a.txt")
	require.NoError(t, err)
	_, err = fw.Write([]byte("content"))
	require.NoError(t, err)
	require.NoError(t, mw.Close())
	r := httptest.NewRequest(http.MethodPost, "/x", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())

	got, err := binder.BindRequest[fileReq](r)
	require.NoError(t, err)
	require.NotNil(t, got.File)
	assert.Equal(t, "a.txt", got.File.Filename)
}

func TestBindPathWinsOverBodyAndQuery(t *testing.T) {
	for _, key := range []string{"token", "Token", "TOKEN"} {
		body := strings.NewReader(`{"` + key + `":"body","ID":2,"id":3}`)
		r := httptest.NewRequest(http.MethodPost, "/x?"+key+"=query&id=1", body)
		r.Header.Set("Content-Type", "application/json")
		got, err := binder.BindRequest[req](withPath(r, "token", "tok", "id", "42"))
		require.NoError(t, err)
		assert.Equal(t, "tok", got.Token, key)
		assert.EqualValues(t, 42, got.ID, key)
	}
	r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("token=form&id=1&name=a"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got, err := binder.BindRequest[req](withPath(r, "token", "tok", "id", "42"))
	require.NoError(t, err)
	assert.Equal(t, "tok", got.Token)
	assert.EqualValues(t, 42, got.ID)
	assert.Equal(t, "a", got.Name)
}

func TestBindPathUnsupportedKind(t *testing.T) {
	type boolReq struct {
		On bool `path:"on"`
	}
	r := withPath(httptest.NewRequest(http.MethodGet, "/", nil), "on", "true")
	_, err := binder.BindRequest[boolReq](r)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "path on")
}

func TestBindGetIgnoresBody(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/x?lang=ru", strings.NewReader(`{"amount":5}`))
	r.Header.Set("Content-Type", "application/json")
	got, err := binder.BindRequest[req](r)
	require.NoError(t, err)
	assert.Equal(t, "ru", got.Lang)
	assert.Zero(t, got.Amount)
}

func TestBindPathIntKinds(t *testing.T) {
	type kindsReq struct {
		U   uint   `path:"u"`
		I32 int32  `path:"i32"`
		U8  uint8  `path:"u8"`
		I16 int16  `path:"i16"`
		U32 uint32 `path:"u32"`
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r = withPath(r, "u", "7", "i32", "-5", "u8", "255", "i16", "-300", "u32", "4000000000")
	got, err := binder.BindRequest[kindsReq](r)
	require.NoError(t, err)
	assert.Equal(t, kindsReq{U: 7, I32: -5, U8: 255, I16: -300, U32: 4000000000}, *got)
}

func TestBindPathIntOverflow(t *testing.T) {
	type smallReq struct {
		N int8 `path:"n"`
	}
	r := withPath(httptest.NewRequest(http.MethodGet, "/", nil), "n", "300")
	_, err := binder.BindRequest[smallReq](r)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "300")
}

func TestBindSkipsUnexportedFields(t *testing.T) {
	type hiddenReq struct {
		ID   string                `path:"id"`
		id   string                `path:"id"`
		file *multipart.FileHeader `          form:"file"`
	}
	r := withPath(httptest.NewRequest(http.MethodGet, "/", nil), "id", "x")
	got, err := binder.BindRequest[hiddenReq](r)
	require.NoError(t, err)
	assert.Equal(t, "x", got.ID)
	assert.Empty(t, got.id)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "a.txt")
	require.NoError(t, err)
	_, err = fw.Write([]byte("content"))
	require.NoError(t, err)
	require.NoError(t, mw.Close())
	r = httptest.NewRequest(http.MethodPost, "/x", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	got, err = binder.BindRequest[hiddenReq](r)
	require.NoError(t, err)
	assert.Nil(t, got.file)
}

func TestBindKeepsMaxBytesError(t *testing.T) {
	bodies := map[string]string{
		"application/json":                  `{"amount":1234567890}`,
		"application/x-www-form-urlencoded": "amount=1234567890",
		"multipart/form-data; boundary=b":   "--b\r\nContent-Disposition: form-data; name=\"amount\"\r\n\r\n1234567890\r\n--b--\r\n",
	}
	for ct, body := range bodies {
		r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		r.Header.Set("Content-Type", ct)
		r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, 4)
		_, err := binder.BindRequest[req](r)
		_, ok := errors.AsType[*http.MaxBytesError](err)
		assert.True(t, ok, "%s: %v", ct, err)
	}
}
