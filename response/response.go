// Package response writes HTTP responses. A handler returns a Response — JSON, Text, XML, Raw,
// Template, File, Redirect, Error and Validation for failures —
// and the endpoint writes it with WriteTo. Every error goes out as the HTTP status of its apperr
// kind (StatusOf) and the body {"error_code", "error_message"}; the cause is never written.
package response

import (
	"net/http"
)

// Response is anything that can write itself to an http.ResponseWriter.
//
// WriteTo should build the whole body before it writes anything, as the built-in responses do: a
// failure before the first write is answered with 500 internal_error, while a failure after it can
// only be logged, since the status and part of the body are already sent.
type Response interface {
	WriteTo(w http.ResponseWriter, r *http.Request) error
}
