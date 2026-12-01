package safejson_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mi7teR/endpoint/internal/safejson"
)

const secret = "9999999999999999"

type payload struct {
	Tok  string    `json:"tok"`
	Key  string    `json:"key"`
	N    int8      `json:"n"`
	Exp  time.Time `json:"exp"`
	Tags []string  `json:"tags"`
}

func TestUnmarshal(t *testing.T) {
	var p payload
	require.NoError(t, safejson.Unmarshal([]byte(`{"tok":"`+secret+`","key":"123"}`), &p))
	assert.Equal(t, payload{Tok: secret, Key: "123"}, p)
}

func TestUnmarshalErrorsDoNotEchoInput(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string // regexp
	}{
		{"wrong type", `{"tok":"` + secret + `","key":123}`, `json field "key": cannot decode into string`},
		{"number overflow", `{"tok":"` + secret + `","n":` + secret + `}`, `json field "n": cannot decode into int8`},
		{"syntax", `{"tok":"` + secret + `",}`, "malformed json at offset 27"},
		{"truncated", `{"tok":"` + secret, "malformed json at offset 24"},
		{"trailing bytes", `{"n":1}` + secret, "malformed json at offset 8"},
		{"value parser error", `{"exp":"` + secret + `"}`, "malformed json"},
		// Go 1.27 adds the element index to the field path.
		{"nested type", `{"tags":[` + secret + `]}`, `json field "tags(\.0)?": cannot decode into string`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p payload
			err := safejson.Unmarshal([]byte(tt.in), &p)
			require.Error(t, err)
			assert.Regexp(t, "^"+tt.want+"$", err.Error())
			assert.NotContains(t, err.Error(), secret)
		})
	}
}
