// Package safejson decodes untrusted JSON (request bodies, cache records) so that errors can be
// logged: an error names the offset, or the field and the Go type, never bytes of the input. It
// matters for secrets and personal data — json-iterator quotes ~50 input bytes in its errors and
// encoding/json quotes a number that does not fit its field.
package safejson

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ErrMalformed is returned when the cause cannot be described without the input.
var ErrMalformed = errors.New("malformed json")

// Unmarshal decodes data into v with encoding/json.
func Unmarshal(data []byte, v any) error {
	err := json.Unmarshal(data, v)
	if err == nil {
		return nil
	}
	if se, ok := errors.AsType[*json.SyntaxError](err); ok {
		return fmt.Errorf("%w at offset %d", ErrMalformed, se.Offset)
	}
	if te, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		// Field is built from struct tags, Value would hold the input: it is left out.
		return fmt.Errorf("json field %q: cannot decode into %s", te.Field, te.Type)
	}
	if _, ok := errors.AsType[*json.InvalidUnmarshalError](err); ok {
		return err // a programming error: names a Go type only
	}
	// Errors of UnmarshalJSON / UnmarshalText methods (time.Time, …) may quote the value.
	return ErrMalformed
}
