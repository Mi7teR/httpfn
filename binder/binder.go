// Package binder fills a request struct from query, path params and the body.
//
// Tags: `form` for query, url-encoded and multipart fields; `path` for http.ServeMux wildcards
// (r.PathValue); `json` for a JSON body. Path params are bound last and always win over the query
// and the body. A path field is a string or any integer kind (int, int8…int64, uint, uint8…uint64);
// a value out of the field's range is an error. Unexported fields are never bound.
// A body is read only for POST, PUT and PATCH.
// Callers must cap the body size (wrap the handler in http.MaxBytesHandler); BindRequest reads the
// whole body; a body over the cap fails with an error that wraps *http.MaxBytesError.
// Errors never quote request values, so they can be logged.
package binder

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/go-playground/form"

	"github.com/Mi7teR/endpoint/internal/safejson"
)

const maxMultipartMem = 32 << 20

var decoder = newDecoder() //nolint:gochecknoglobals // the decoder caches struct info; one per process.

var (
	errUnsupportedPathKind = errors.New("unsupported field kind for a path param")
	errInvalidForm         = errors.New("invalid form value")
	errMalformedBody       = errors.New("malformed body")
)

func newDecoder() *form.Decoder {
	d := form.NewDecoder()
	d.SetMode(form.ModeExplicit)
	return d
}

// BindRequest returns a *T filled from r.
func BindRequest[T any](r *http.Request) (*T, error) {
	var req T
	if err := decoder.Decode(&req, r.URL.Query()); err != nil {
		return nil, formError("query", err)
	}
	if hasBody(r.Method) {
		if err := bindBody(r, &req); err != nil {
			return nil, err
		}
	}
	// Path params go last: a query or body key named like a path field must not override it.
	if err := bindPath(r, reflect.ValueOf(&req).Elem()); err != nil {
		return nil, err
	}
	return &req, nil
}

func bindBody(r *http.Request, req any) error {
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		if err := bindMultipart(r, req); err != nil {
			return err
		}
	case strings.HasPrefix(ct, "application/x-www-form-urlencoded"):
		if err := r.ParseForm(); err != nil {
			return bodyError("form", err)
		}
		if err := decoder.Decode(req, r.PostForm); err != nil {
			return formError("form", err)
		}
	default:
		if err := bindJSON(r, req); err != nil {
			return err
		}
	}
	return nil
}

func hasBody(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch
}

func bindJSON(r *http.Request, req any) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}
	if len(body) == 0 {
		return nil
	}
	if err = safejson.Unmarshal(body, req); err != nil {
		return fmt.Errorf("json body: %w", err)
	}
	return nil
}

func bindPath(r *http.Request, rv reflect.Value) error {
	rt := rv.Type()
	for i := range rt.NumField() {
		f := rt.Field(i)
		name := f.Tag.Get("path")
		if name == "" || !f.IsExported() {
			continue
		}
		val := r.PathValue(name)
		if val == "" {
			continue
		}
		if err := setScalar(rv.Field(i), val); err != nil {
			return fmt.Errorf("path %s: %w", name, err)
		}
	}
	return nil
}

func setScalar(f reflect.Value, val string) error {
	switch f.Kind() { //nolint:exhaustive // path params are strings or integers only.
	case reflect.String:
		f.SetString(val)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(val, 10, f.Type().Bits())
		if err != nil {
			return fmt.Errorf("parse int: %w", numError(err))
		}
		f.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(val, 10, f.Type().Bits())
		if err != nil {
			return fmt.Errorf("parse uint: %w", numError(err))
		}
		f.SetUint(n)
	default:
		return errUnsupportedPathKind
	}
	return nil
}

func bindMultipart(r *http.Request, req any) error {
	//nolint:gosec // body size is capped by the caller (http.MaxBytesHandler)
	if err := r.ParseMultipartForm(maxMultipartMem); err != nil {
		return bodyError("multipart", err)
	}
	if err := decoder.Decode(req, r.MultipartForm.Value); err != nil {
		return formError("multipart", err)
	}
	rv := reflect.ValueOf(req).Elem()
	rt := rv.Type()
	fileType := reflect.TypeFor[*multipart.FileHeader]()
	for i := range rt.NumField() {
		f := rt.Field(i)
		name := f.Tag.Get("form")
		if name == "" || f.Type != fileType || !f.IsExported() {
			continue
		}
		if files := r.MultipartForm.File[name]; len(files) > 0 {
			rv.Field(i).Set(reflect.ValueOf(files[0]))
		}
	}
	return nil
}

// bodyError keeps *http.MaxBytesError and replaces any other parse error with errMalformedBody:
// form and multipart parse errors quote the request bytes.
func bodyError(where string, err error) error {
	if mbe, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return fmt.Errorf("%s: %w", where, mbe)
	}
	return fmt.Errorf("%s: %w", where, errMalformedBody)
}

// numError drops the input that strconv quotes, keeping ErrSyntax or ErrRange.
func numError(err error) error {
	if ne, ok := errors.AsType[*strconv.NumError](err); ok {
		return ne.Err
	}
	return err
}

// formError names the fields that failed without their values: form errors quote the values.
func formError(where string, err error) error {
	var de form.DecodeErrors
	if !errors.As(err, &de) {
		return fmt.Errorf("%s: %w", where, errInvalidForm)
	}
	fields := make([]string, 0, len(de))
	for ns := range de {
		name, _, _ := strings.Cut(ns, "[") // map keys inside [] come from the request
		fields = append(fields, name)
	}
	slices.Sort(fields)
	return fmt.Errorf("%s: %w: %s", where, errInvalidForm, strings.Join(slices.Compact(fields), ", "))
}
