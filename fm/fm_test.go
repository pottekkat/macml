package fm_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/fm"
)

func start(t *testing.T) *fm.Server {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		_, err := fm.Start(t.Context(), &macml.Config{CacheDir: t.TempDir()})
		if !errors.Is(err, macml.ErrUnsupportedPlatform) {
			t.Fatalf("Start: got %v, want ErrUnsupportedPlatform", err)
		}
		t.Skip("fm needs macOS on Apple silicon")
	}
	s, err := fm.Start(t.Context(), nil)
	if errors.Is(err, macml.ErrUnavailable) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func chat(t *testing.T, s *fm.Server, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.BaseURL()+"/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.HTTPClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK {
		t.Fatalf("got %s", res.Status)
	}
	return res
}

func TestModels(t *testing.T) {
	s := start(t)
	models, err := s.Models(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range models {
		if m.Name == "system" {
			if !m.Available {
				t.Errorf("system model is not available: %s", m.Reason)
			}
			return
		}
	}
	t.Errorf("got %+v, want a system model", models)
}

func TestChat(t *testing.T) {
	s := start(t)
	res := chat(t, s, `{"model":"system","messages":[{"role":"user","content":"Reply with the word yes."}]}`)
	var completion struct {
		Object  string `json:"object"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&completion); err != nil {
		t.Fatal(err)
	}
	if completion.Object != "chat.completion" || len(completion.Choices) != 1 || completion.Choices[0].Message.Content == "" {
		t.Errorf("got %+v, want one chat completion", completion)
	}
}

func TestChatStream(t *testing.T) {
	s := start(t)
	res := chat(t, s, `{"model":"system","stream":true,"messages":[{"role":"user","content":"Reply with the word yes."}]}`)
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("got Content-Type %q, want text/event-stream", ct)
	}
	sc := bufio.NewScanner(res.Body)
	var last string
	for sc.Scan() {
		if line := sc.Text(); line != "" {
			last = line
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if last != "data: [DONE]" {
		t.Errorf("stream ended with %q, want data: [DONE]", last)
	}
}

func socketDirs(t *testing.T) []string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(os.TempDir(), "macml-fm-*"))
	if err != nil {
		t.Fatal(err)
	}
	return dirs
}

func TestClose(t *testing.T) {
	s := start(t)
	before := socketDirs(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Models(t.Context()); !errors.Is(err, macml.ErrClosed) {
		t.Errorf("Models after Close: got %v, want ErrClosed", err)
	}
	if after := socketDirs(t); len(after) != len(before)-1 {
		t.Errorf("Close left the socket directory: before %v, after %v", before, after)
	}
}

func TestStartCancelled(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("fm needs macOS on Apple silicon")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := fm.Start(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestConcurrent(t *testing.T) {
	s1 := start(t)
	s2 := start(t)
	for _, s := range []*fm.Server{s1, s2} {
		if _, err := s.Models(t.Context()); err != nil {
			t.Error(err)
		}
	}
}
