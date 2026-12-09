// Package helper runs the macml helper executable and calls its methods.
//
// The helper reads JSON-RPC 2.0 messages from standard input and writes
// replies to standard output, one message per line. The first call is
// "initialize", which checks that both sides speak the same protocol
// version. A "$/cancelRequest" notification cancels a request, and the
// helper still sends exactly one reply for it. The helper exits when its
// standard input is closed.
package helper

import (
	"context"
	"sync"

	"github.com/pottekkat/macml"
)

// Client calls helper methods. It starts a new helper on the next call if
// the current one exits. It is safe for concurrent use.
type Client struct {
	path string

	// sem guards proc and closed. It is a channel so that waiting for it
	// can be cancelled.
	sem    chan struct{}
	proc   *process
	closed bool

	// done is closed when Close is called, to stop a helper that is still
	// starting.
	done      chan struct{}
	closeOnce sync.Once
}

// Start finds or extracts the helper and starts it. ctx bounds only the
// startup.
func Start(ctx context.Context, cfg *macml.Config) (*Client, error) {
	path, err := resolve(cfg)
	if err != nil {
		return nil, err
	}
	c := &Client{path: path, sem: make(chan struct{}, 1), done: make(chan struct{})}
	if _, err := c.process(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

// Call calls method with params and decodes the reply into result, which
// may be nil. If ctx is done first, Call cancels the request and returns
// the context's error.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	p, err := c.process(ctx)
	if err != nil {
		return err
	}
	return p.call(ctx, method, params, result)
}

func (c *Client) process(ctx context.Context) (*process, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case c.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		return nil, macml.ErrClosed
	}
	defer func() { <-c.sem }()
	if c.closed {
		return nil, macml.ErrClosed
	}
	if c.proc != nil && !c.proc.exited() {
		return c.proc, nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-c.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	p, err := startProcess(ctx, c.path)
	if err != nil {
		select {
		case <-c.done:
			return nil, macml.ErrClosed
		default:
			return nil, err
		}
	}
	c.proc = p
	return p, nil
}

// Close stops the helper. Calls in progress return [macml.ErrClosed].
// Close always returns nil.
func (c *Client) Close() error {
	c.closeOnce.Do(func() { close(c.done) })
	c.sem <- struct{}{}
	defer func() { <-c.sem }()
	if c.closed {
		return nil
	}
	c.closed = true
	if c.proc != nil {
		c.proc.close()
	}
	return nil
}
