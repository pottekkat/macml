// Package fm starts fm serve, the OpenAI-compatible server for Apple's
// on-device language model that ships with macOS 27, and connects to it.
//
// The server listens on a Unix socket in a private directory, so no other
// user or website can reach it. To use it with an OpenAI client library,
// pass the library [Server.BaseURL] and [Server.HTTPClient].
//
// Before fm serve runs for the first time, an administrator must accept the
// Foundation Models terms with sudo fm license.
//
// The model reads 8,192 tokens at once, its answer included. fm serve ignores
// max_tokens and logprobs, and rejects stop, n above 1 and the json_object
// response format; use json_schema for structured output.
package fm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/internal/helper"
)

// Server is a running fm serve. It is safe for concurrent use. Close stops
// it.
type Server struct {
	helper    *helper.Client
	dir       string
	transport *http.Transport
	client    *http.Client
	closed    atomic.Bool
}

// Model is a model the server offers.
type Model struct {
	// Name is the name to pass as the model in requests: "system" for the
	// on-device model, "pcc" for Private Cloud Compute.
	Name string

	Available bool

	// Reason says why the model is not available.
	Reason string
}

// Start starts a server and waits until it is ready. ctx bounds only the
// startup. A nil cfg uses the defaults.
//
// Start returns an error matching [macml.ErrUnavailable] if this Mac has no
// fm command, which needs macOS 27, or if the on-device model is not
// available, for example because Apple Intelligence is turned off.
func Start(ctx context.Context, cfg *macml.Config) (*Server, error) {
	h, err := helper.Start(ctx, cfg)
	if err != nil {
		return nil, err
	}
	dir, socket, err := socketPath()
	if err != nil {
		_ = h.Close()
		return nil, err
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
	}
	s := &Server{
		helper:    h,
		dir:       dir,
		transport: transport,
		client:    &http.Client{Transport: streamDefault{transport}},
	}
	if err := s.start(ctx, socket); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

// maxSocketPath is the longest path a Unix socket can have on macOS.
const maxSocketPath = 103

// socketPath makes a private directory for the server's socket. A long
// TMPDIR can make the path too long, and then the directory is made in
// /tmp.
func socketPath() (dir, socket string, err error) {
	for _, base := range []string{"", "/tmp"} {
		dir, err = os.MkdirTemp(base, "macml-fm-")
		if err != nil {
			return "", "", err
		}
		socket = filepath.Join(dir, "fm.sock")
		if len(socket) <= maxSocketPath {
			return dir, socket, nil
		}
		_ = os.Remove(dir)
	}
	return "", "", fmt.Errorf("fm: socket path %s is too long", socket)
}

func (s *Server) start(ctx context.Context, socket string) error {
	if err := s.helper.Call(ctx, "fm.serve", map[string]string{"socket": socket}, nil); err != nil {
		return err
	}
	// The socket exists once fm serve has bound it, which can be a moment
	// before it accepts connections.
	var models []Model
	var err error
	for range 50 {
		if models, err = s.Models(ctx); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	if err != nil {
		return err
	}
	for _, m := range models {
		if m.Name == "system" {
			if m.Available {
				return nil
			}
			return &macml.Error{Op: "fm.serve", Code: macml.CodeUnavailable, Message: m.Reason}
		}
	}
	return &macml.Error{Op: "fm.serve", Code: macml.CodeUnavailable, Message: "fm serve has no system model"}
}

// BaseURL is the base URL of the server's OpenAI-compatible API. Requests
// to it work only through [Server.HTTPClient].
func (s *Server) BaseURL() string {
	return "http://fm/v1"
}

// HTTPClient returns a new client that sends requests to the server's
// socket.
//
// fm serve streams its answer unless a chat completion request sets
// "stream" to false, which most OpenAI clients leave out. The client sets it
// to false in requests that don't set it.
func (s *Server) HTTPClient() *http.Client {
	return &http.Client{Transport: s.client.Transport}
}

// Models reports the server's models and whether each is available.
func (s *Server) Models(ctx context.Context) ([]Model, error) {
	if s.closed.Load() {
		return nil, macml.ErrClosed
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://fm/health", http.NoBody)
	if err != nil {
		return nil, err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fm: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fm: health check: %s", res.Status)
	}
	var health struct {
		Models []struct {
			Name      string `json:"name"`
			Available bool   `json:"available"`
			Reason    string `json:"reason"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&health); err != nil {
		return nil, fmt.Errorf("fm: health check: %w", err)
	}
	models := make([]Model, len(health.Models))
	for i, m := range health.Models {
		models[i] = Model{Name: m.Name, Available: m.Available, Reason: m.Reason}
	}
	return models, nil
}

// Close stops the server. Requests in progress fail.
func (s *Server) Close() error {
	s.closed.Store(true)
	err := s.helper.Close()
	s.transport.CloseIdleConnections()
	return errors.Join(err, os.RemoveAll(s.dir))
}

type streamDefault struct {
	base http.RoundTripper
}

func (t streamDefault) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPost || req.Body == nil || req.Body == http.NoBody ||
		!strings.HasSuffix(req.URL.Path, "/chat/completions") {
		return t.base.RoundTrip(req)
	}
	// Closing the body stops ReadAll when the request is cancelled.
	ctx := req.Context()
	stop := context.AfterFunc(ctx, func() { _ = req.Body.Close() })
	body, err := io.ReadAll(req.Body)
	if !stop() {
		return nil, ctx.Err()
	}
	_ = req.Body.Close()
	if err != nil {
		return nil, err
	}
	body = withStreamDefault(body)
	req = req.Clone(req.Context())
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	req.ContentLength = int64(len(body))
	return t.base.RoundTrip(req)
}

func (t streamDefault) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

func withStreamDefault(body []byte) []byte {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return body
	}
	if v, ok := fields["stream"]; ok && string(v) != "null" {
		return body
	}
	fields["stream"] = json.RawMessage("false")
	out, err := json.Marshal(fields)
	if err != nil {
		return body
	}
	return out
}
