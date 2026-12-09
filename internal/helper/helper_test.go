package helper

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pottekkat/macml"
)

func start(t *testing.T, cfg *macml.Config) *Client {
	t.Helper()
	c, err := Start(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func pid(t *testing.T, c *Client) int {
	t.Helper()
	var p int
	if err := c.Call(t.Context(), "pid", nil, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCall(t *testing.T) {
	c := start(t, fakeConfig(t))
	in := map[string]string{"text": "line one\nline two   \"quoted\""}
	var out map[string]string
	if err := c.Call(t.Context(), "echo", in, &out); err != nil {
		t.Fatal(err)
	}
	if out["text"] != in["text"] {
		t.Errorf("echo = %q, want %q", out["text"], in["text"])
	}
	if err := c.Call(t.Context(), "echo", in, nil); err != nil {
		t.Errorf("Call with nil result: %v", err)
	}
}

func TestCallConcurrent(t *testing.T) {
	c := start(t, fakeConfig(t))
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			var out int
			if err := c.Call(t.Context(), "echo", i, &out); err != nil {
				t.Error(err)
				return
			}
			if out != i {
				t.Errorf("echo(%d) = %d", i, out)
			}
		})
	}
	wg.Wait()
}

func TestCallErrors(t *testing.T) {
	c := start(t, fakeConfig(t))

	err := c.Call(t.Context(), "invalid", nil, nil)
	if !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("invalid: got %v, want ErrInvalidInput", err)
	}
	if got, want := err.Error(), "macml: invalid: bad input"; got != want {
		t.Errorf("invalid: message %q, want %q", got, want)
	}

	err = c.Call(t.Context(), "framework", nil, nil)
	e, ok := errors.AsType[*macml.Error](err)
	if !ok {
		t.Fatalf("framework: got %v, want *macml.Error", err)
	}
	if !errors.Is(err, macml.ErrFramework) || e.Domain != "com.apple.Vision" || e.FrameworkCode != 9 {
		t.Errorf("framework: got %+v", e)
	}

	err = c.Call(t.Context(), "nope", nil, nil)
	if !errors.Is(err, macml.ErrHelper) {
		t.Errorf("unknown method: got %v, want ErrHelper", err)
	}

	err = c.Call(t.Context(), "badResult", nil, new(int))
	if !errors.Is(err, macml.ErrHelper) {
		t.Errorf("bad result: got %v, want ErrHelper", err)
	}

	if err := c.Call(t.Context(), "nullResult", nil, nil); err != nil {
		t.Errorf("null result: %v", err)
	}

	err = c.Call(t.Context(), "echo", func() {}, nil)
	if !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("unencodable params: got %v, want ErrInvalidInput", err)
	}

	if err := c.Call(t.Context(), "echo", 1, nil); err != nil {
		t.Errorf("helper unusable after errors: %v", err)
	}
}

func TestCallTooLarge(t *testing.T) {
	c := start(t, fakeConfig(t))
	err := c.Call(t.Context(), "echo", strings.Repeat("x", maxMessageSize), nil)
	if !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("got %v, want ErrInvalidInput", err)
	}
}

func TestCancel(t *testing.T) {
	c := start(t, fakeConfig(t))
	before := pid(t, c)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	err := c.Call(ctx, "wait", nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want DeadlineExceeded", err)
	}

	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	if err := c.Call(ctx, "echo", 1, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled context: got %v, want Canceled", err)
	}

	if after := pid(t, c); after != before {
		t.Errorf("helper restarted after cancel: pid %d, then %d", before, after)
	}
}

func TestCrash(t *testing.T) {
	c := start(t, fakeConfig(t))
	before := pid(t, c)

	err := c.Call(t.Context(), "crash", nil, nil)
	if !errors.Is(err, macml.ErrHelper) {
		t.Fatalf("got %v, want ErrHelper", err)
	}
	if !strings.Contains(err.Error(), "exit status 3") || !strings.Contains(err.Error(), "fatal error: boom") {
		t.Errorf("error %q lacks the exit status or stderr", err)
	}

	if after := pid(t, c); after == before {
		t.Error("helper was not restarted after a crash")
	}
}

func TestCrashFailsPendingCalls(t *testing.T) {
	c := start(t, fakeConfig(t))
	errc := make(chan error)
	go func() { errc <- c.Call(t.Context(), "hang", nil, nil) }()
	waitMark(t, "hang")
	_ = c.Call(t.Context(), "crash", nil, nil)
	if err := <-errc; !errors.Is(err, macml.ErrHelper) {
		t.Errorf("pending call: got %v, want ErrHelper", err)
	}
}

func TestGarbage(t *testing.T) {
	c := start(t, fakeConfig(t))
	err := c.Call(t.Context(), "garbage", nil, nil)
	if !errors.Is(err, macml.ErrHelper) || !strings.Contains(err.Error(), "malformed") {
		t.Errorf("got %v, want a malformed message ErrHelper", err)
	}
	if err := c.Call(t.Context(), "echo", 1, nil); err != nil {
		t.Errorf("helper not restarted: %v", err)
	}
}

func TestNoResult(t *testing.T) {
	c := start(t, fakeConfig(t))
	err := c.Call(t.Context(), "noResult", nil, nil)
	if !errors.Is(err, macml.ErrHelper) || !strings.Contains(err.Error(), "neither") {
		t.Errorf("got %v, want an ErrHelper for a reply with no result", err)
	}
	if err := c.Call(t.Context(), "echo", 1, nil); err != nil {
		t.Errorf("helper not restarted: %v", err)
	}
}

func TestStdoutClosed(t *testing.T) {
	c := start(t, fakeConfig(t))
	if err := c.Call(t.Context(), "closeStdout", nil, nil); !errors.Is(err, macml.ErrHelper) {
		t.Errorf("got %v, want ErrHelper", err)
	}
	if err := c.Call(t.Context(), "echo", 1, nil); err != nil {
		t.Errorf("helper not restarted: %v", err)
	}
}

func TestCloseDuringRestart(t *testing.T) {
	c := start(t, fakeConfig(t))
	_ = c.Call(t.Context(), "crash", nil, nil)

	t.Setenv(fakeInitEnv, "hang")
	errc := make(chan error)
	go func() { errc <- c.Call(context.Background(), "echo", 1, nil) }()
	waitMark(t, "initialize")

	begin := time.Now()
	_ = c.Close()
	if d := time.Since(begin); d > closeTimeout+time.Second {
		t.Errorf("Close took %v", d)
	}
	if err := <-errc; !errors.Is(err, macml.ErrClosed) {
		t.Errorf("pending call: got %v, want ErrClosed", err)
	}
}

func TestClose(t *testing.T) {
	c := start(t, fakeConfig(t))
	errc := make(chan error)
	go func() { errc <- c.Call(t.Context(), "hang", nil, nil) }()
	waitMark(t, "hang")

	begin := time.Now()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begin); d >= closeTimeout {
		t.Errorf("Close took %v; the helper should exit when stdin closes", d)
	}
	if err := <-errc; !errors.Is(err, macml.ErrClosed) {
		t.Errorf("pending call: got %v, want ErrClosed", err)
	}
	if err := c.Call(t.Context(), "echo", 1, nil); !errors.Is(err, macml.ErrClosed) {
		t.Errorf("call after Close: got %v, want ErrClosed", err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

func TestCloseKills(t *testing.T) {
	c := start(t, fakeConfig(t))
	if err := c.Call(t.Context(), "ignoreEOF", nil, nil); err != nil {
		t.Fatal(err)
	}
	begin := time.Now()
	_ = c.Close()
	if d := time.Since(begin); d < closeTimeout || d > closeTimeout+time.Second {
		t.Errorf("Close took %v, want about %v", d, closeTimeout)
	}
}

func TestStartErrors(t *testing.T) {
	t.Run("protocol mismatch", func(t *testing.T) {
		cfg := fakeConfig(t)
		t.Setenv(fakeProtocolEnv, "2")
		_, err := Start(t.Context(), cfg)
		if !errors.Is(err, macml.ErrHelper) || !strings.Contains(err.Error(), "protocol version 2") {
			t.Errorf("got %v, want a protocol version ErrHelper", err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		_, err := Start(t.Context(), &macml.Config{HelperPath: "/nonexistent/macml-helper"})
		if !errors.Is(err, macml.ErrHelper) {
			t.Errorf("got %v, want ErrHelper", err)
		}
	})
	t.Run("relative", func(t *testing.T) {
		_, err := Start(t.Context(), &macml.Config{HelperPath: "macml-helper"})
		if !errors.Is(err, macml.ErrInvalidInput) || !strings.Contains(err.Error(), "not absolute") {
			t.Errorf("got %v, want a not absolute error", err)
		}
	})
	t.Run("env", func(t *testing.T) {
		cfg := fakeConfig(t)
		t.Setenv(pathEnv, cfg.HelperPath)
		c := start(t, nil)
		if err := c.Call(t.Context(), "echo", 1, nil); err != nil {
			t.Error(err)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		cfg := fakeConfig(t)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := Start(ctx, cfg); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v, want Canceled", err)
		}
		// A missing helper fails to start, so any other error means Start
		// tried to run it.
		for range 20 {
			_, err := Start(ctx, &macml.Config{HelperPath: "/nonexistent/macml-helper"})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v, want Canceled", err)
			}
		}
	})
}

func TestTail(t *testing.T) {
	tl := &tail{max: 8}
	_, _ = tl.Write([]byte("hello "))
	_, _ = tl.Write([]byte("world\n"))
	if got := tl.String(); got != "o world" {
		t.Errorf("tail = %q, want %q", got, "o world")
	}
}
