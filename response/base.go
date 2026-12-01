package response

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
)

// JSON writes Data as JSON. Status 0 means 200.
type JSON struct {
	Status int
	Header http.Header
	Data   any
}

func (r JSON) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	body, err := json.Marshal(r.Data)
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	return write(w, r.Status, r.Header, "application/json", body)
}

// Text writes a plain-text body, e.g. "OK" for a provider callback.
type Text struct {
	Status int
	Header http.Header
	Body   string
}

func (r Text) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	return write(w, r.Status, r.Header, "text/plain; charset=utf-8", []byte(r.Body))
}

// XML writes Data as an XML document with the standard <?xml?> header.
type XML struct {
	Status int
	Header http.Header
	Data   any
}

func (r XML) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	body, err := xml.Marshal(r.Data)
	if err != nil {
		return fmt.Errorf("marshal xml: %w", err)
	}
	return write(w, r.Status, r.Header, "application/xml; charset=utf-8", append([]byte(xml.Header), body...))
}

// Raw writes Body as is, for bodies built elsewhere (HTML from checkout, Apple's JSON).
type Raw struct {
	Status      int
	Header      http.Header
	ContentType string
	Body        []byte
}

func (r Raw) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	return write(w, r.Status, r.Header, r.ContentType, r.Body)
}

// Template renders the template Name of Tmpl with Data as an HTML page.
type Template struct {
	Status int
	Header http.Header
	Tmpl   *template.Template
	Name   string
	Data   any
}

func (r Template) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	var buf bytes.Buffer
	if err := r.Tmpl.ExecuteTemplate(&buf, r.Name, r.Data); err != nil {
		return fmt.Errorf("render %s: %w", r.Name, err)
	}
	return write(w, r.Status, r.Header, "text/html; charset=utf-8", buf.Bytes())
}

// File sends Data as a file; Inline asks the browser to show it instead of downloading.
type File struct {
	Name        string
	ContentType string
	Inline      bool
	Data        []byte
}

func (r File) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	disposition := "attachment"
	if r.Inline {
		disposition = "inline"
	}
	h := http.Header{"Content-Disposition": {fmt.Sprintf("%s; filename=%q", disposition, r.Name)}}
	return write(w, http.StatusOK, h, r.ContentType, r.Data)
}

// Redirect sends the client to URL. Status 0 means 302.
type Redirect struct {
	URL    string
	Status int
}

func (r Redirect) WriteTo(w http.ResponseWriter, _ *http.Request) error {
	status := r.Status
	if status == 0 {
		status = http.StatusFound
	}
	w.Header().Set("Location", r.URL)
	w.WriteHeader(status)
	return nil
}

// write sends a complete body: extra headers, then Content-Type and Content-Length, then the body.
func write(w http.ResponseWriter, status int, header http.Header, contentType string, body []byte) error {
	for k, vs := range header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	return nil
}
