package apperr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Mi7teR/endpoint/apperr"
)

func TestFrom(t *testing.T) {
	cause := errors.New("db down")
	wrapped := fmt.Errorf("load: %w", apperr.Wrap(apperr.KindNotFound, "order_not_found", "order not found", cause))

	got := apperr.From(wrapped)
	assert.Equal(t, apperr.KindNotFound, got.Kind)
	assert.Equal(t, "order_not_found", got.Code)
	require.ErrorIs(t, got, cause)

	plain := apperr.From(errors.New("boom"))
	assert.Equal(t, apperr.KindInternal, plain.Kind)
	assert.Equal(t, apperr.CodeInternal, plain.Code)
	assert.Equal(t, "internal error", plain.Message)
}

func TestErrorString(t *testing.T) {
	assert.Equal(t, "c: m", apperr.New(apperr.KindInvalid, "c", "m").Error())
	assert.Equal(t, "c: m: x", apperr.Wrap(apperr.KindInvalid, "c", "m", errors.New("x")).Error())
}
