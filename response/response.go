// Package response writes HTTP responses. A handler returns a Response — JSON, Text, XML, Raw,
// Template, File, Redirect, Error and Validation for failures —
// and the endpoint writes it with WriteTo. Every error goes out as the HTTP status of its apperr
// kind (StatusOf) and the body {"error_code", "error_message"}; the cause is never written.
package response

import (
	"net/http"
)

// Response is anything that can write itself to an http.ResponseWriter.
type Response interface {
	WriteTo(w http.ResponseWriter, r *http.Request) error
}
