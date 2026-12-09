package fm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
		{`{"stream":null}`, `{"stream":false}`},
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

func TestSocketPathLongTMPDIR(t *testing.T) {
	long := filepath.Join(t.TempDir(), strings.Repeat("x", 120))
	if err := os.Mkdir(long, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", long)
	dir, socket, err := socketPath()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if len(socket) > maxSocketPath || !strings.HasPrefix(socket, "/tmp/") {
		t.Errorf("socket path %q, want one in /tmp of at most %d bytes", socket, maxSocketPath)
	}
}
