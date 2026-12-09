package fm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestWithStreamDefault(t *testing.T) {
	tests := []struct{ in, want string }{
		{`{"model":"system"}`, `{"model":"system","stream":false}`},
		{` {"model":"system"} `, `{"model":"system","stream":false}`},
		{`{}`, `{"stream":false}`},
		{`{"stream":true,"model":"system"}`, `{"stream":true,"model":"system"}`},
		{`{"stream":false}`, `{"stream":false}`},
		{`[1,2]`, `[1,2]`},
		{`null`, `null`},
		{`not json`, `not json`},
		{``, ``},
	}
	for _, tt := range tests {
		if got := string(withStreamDefault([]byte(tt.in))); got != tt.want {
			t.Errorf("withStreamDefault(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestStreamDefaultCancel(t *testing.T) {
	body, w := io.Pipe()
	defer w.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://fm/v1/chat/completions", body)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (streamDefault{base: http.DefaultTransport}).RoundTrip(req); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}
}
