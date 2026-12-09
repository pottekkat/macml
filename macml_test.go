package macml_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/pottekkat/macml"
)

func TestErrorIs(t *testing.T) {
	sentinels := []error{macml.ErrInvalidInput, macml.ErrUnavailable, macml.ErrFramework, macml.ErrHelper, macml.ErrClosed}
	tests := []struct {
		code macml.Code
		want error
	}{
		{macml.CodeInvalidInput, macml.ErrInvalidInput},
		{macml.CodeUnavailable, macml.ErrUnavailable},
		{macml.CodeFramework, macml.ErrFramework},
		{-32601, macml.ErrHelper},
		{-32603, macml.ErrHelper},
		{42, nil},
	}
	for _, tt := range tests {
		err := fmt.Errorf("wrapped: %w", &macml.Error{Op: "test", Code: tt.code, Message: "failed"})
		for _, s := range sentinels {
			want := tt.want != nil && errors.Is(tt.want, s)
			if got := errors.Is(err, s); got != want {
				t.Errorf("code %d: errors.Is(err, %v) = %v", tt.code, s, got)
			}
		}
	}
}

func TestErrorMessage(t *testing.T) {
	err := &macml.Error{Op: "vision.recognizeText", Code: macml.CodeInvalidInput, Message: "cannot read x.png"}
	if got, want := err.Error(), "macml: vision.recognizeText: cannot read x.png"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
