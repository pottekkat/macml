package helper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/pottekkat/macml"
)

const (
	protocolVersion = 1

	// maxMessageSize bounds a single message in either direction. Requests
	// that carry image bytes are the largest.
	maxMessageSize = 64 << 20

	// closeTimeout is how long Close waits for the helper to exit after its
	// standard input is closed before killing it.
	closeTimeout = 2 * time.Second

	stderrTailSize = 4 << 10
)

type request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitzero"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type response struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *responseError  `json:"error"`
}

type responseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    *struct {
		Domain string `json:"domain"`
		Code   int    `json:"code"`
	} `json:"data"`
}

type initializeParams struct {
	ProtocolVersion int `json:"protocolVersion"`
}

type initializeResult struct {
	ProtocolVersion int    `json:"protocolVersion"`
	Version         string `json:"version"`
	OS              string `json:"os"`
}

type cancelParams struct {
	ID int64 `json:"id"`
}

// process is one running helper. It fails all calls once the helper exits;
// [Client] replaces it with a new one.
type process struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr *tail

	writeMu sync.Mutex

	mu      sync.Mutex
	nextID  int64
	pending map[int64]chan *response // nil after exit
	closing bool
	err     error // why the process exited; set before done is closed

	done chan struct{}
}

func startProcess(ctx context.Context, path string) (*process, error) {
	cmd := exec.Command(path)
	cmd.WaitDelay = closeTimeout
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", macml.ErrHelper, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", macml.ErrHelper, err)
	}
	p := &process{
		cmd:     cmd,
		stdin:   stdin,
		stderr:  &tail{max: stderrTailSize},
		pending: make(map[int64]chan *response),
		done:    make(chan struct{}),
	}
	cmd.Stderr = p.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", macml.ErrHelper, err)
	}
	go p.read(stdout)

	var res initializeResult
	err = p.call(ctx, "initialize", initializeParams{ProtocolVersion: protocolVersion}, &res)
	if err == nil && res.ProtocolVersion != protocolVersion {
		err = fmt.Errorf("%w: helper speaks protocol version %d, want %d",
			macml.ErrHelper, res.ProtocolVersion, protocolVersion)
	}
	if err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func (p *process) call(ctx context.Context, method string, params, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ch := make(chan *response, 1)
	p.mu.Lock()
	if p.pending == nil {
		p.mu.Unlock()
		return p.err
	}
	p.nextID++
	id := p.nextID
	p.pending[id] = ch
	p.mu.Unlock()

	if err := p.send(request{JSONRPC: "2.0", ID: id, Method: method, Params: params}); err != nil {
		p.forget(id)
		if errors.Is(err, macml.ErrInvalidInput) {
			return err
		}
		// A failed write means the helper is exiting, and the reader will
		// report why.
		select {
		case <-p.done:
			return p.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	select {
	case res := <-ch:
		return decode(method, res, result)
	case <-p.done:
		select {
		case res := <-ch:
			return decode(method, res, result)
		default:
			return p.err
		}
	case <-ctx.Done():
		p.forget(id)
		// The helper replies to the cancelled request anyway; read drops the
		// reply because the id is no longer pending. The notification is sent
		// in the background so that it does not wait behind another write.
		go func() {
			_ = p.send(request{JSONRPC: "2.0", Method: "$/cancelRequest", Params: cancelParams{ID: id}})
		}()
		return ctx.Err()
	}
}

func (p *process) send(req request) error {
	b, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("%w: %w", macml.ErrInvalidInput, err)
	}
	if len(b) >= maxMessageSize {
		return fmt.Errorf("%w: request is %d bytes, the limit is %d", macml.ErrInvalidInput, len(b), maxMessageSize)
	}
	b = append(b, '\n')
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err = p.stdin.Write(b)
	return err
}

func (p *process) forget(id int64) {
	p.mu.Lock()
	delete(p.pending, id)
	p.mu.Unlock()
}

func decode(method string, res *response, result any) error {
	if e := res.Error; e != nil {
		err := &macml.Error{Op: method, Code: macml.Code(e.Code), Message: e.Message}
		if e.Data != nil {
			err.Domain = e.Data.Domain
			err.FrameworkCode = e.Data.Code
		}
		return err
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(res.Result, result); err != nil {
		return fmt.Errorf("%w: decode %s result: %w", macml.ErrHelper, method, err)
	}
	return nil
}

// read dispatches replies until the helper's standard output ends, then
// reaps the helper and fails pending calls.
func (p *process) read(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64<<10), maxMessageSize)
	var protoErr error
	for sc.Scan() {
		var res response
		if err := json.Unmarshal(sc.Bytes(), &res); err != nil {
			protoErr = fmt.Errorf("malformed message from helper: %w", err)
			break
		}
		if res.ID == 0 {
			continue
		}
		if res.Result == nil && res.Error == nil {
			protoErr = fmt.Errorf("reply to request %d has neither a result nor an error", res.ID)
			break
		}
		p.mu.Lock()
		ch := p.pending[res.ID]
		delete(p.pending, res.ID)
		p.mu.Unlock()
		if ch != nil {
			ch <- &res
		}
	}
	if protoErr == nil {
		protoErr = sc.Err()
	}
	if protoErr != nil {
		_ = p.cmd.Process.Kill()
	}
	// A helper that closes its standard output but keeps running can no
	// longer reply, so it is killed.
	timer := time.AfterFunc(closeTimeout, func() { _ = p.cmd.Process.Kill() })
	waitErr := p.cmd.Wait()
	timer.Stop()

	p.mu.Lock()
	switch {
	case p.closing:
		p.err = macml.ErrClosed
	case protoErr != nil:
		p.err = fmt.Errorf("%w: %w", macml.ErrHelper, protoErr)
	default:
		p.err = fmt.Errorf("%w: %s", macml.ErrHelper, exitReason(waitErr, p.stderr.String()))
	}
	p.pending = nil
	p.mu.Unlock()
	close(p.done)
}

func exitReason(waitErr error, stderr string) string {
	reason := "exited"
	if waitErr != nil {
		reason = waitErr.Error()
	}
	if stderr != "" {
		reason += ": " + stderr
	}
	return reason
}

func (p *process) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// close asks the helper to exit by closing its standard input, and kills it
// if it has not exited after closeTimeout.
func (p *process) close() {
	p.mu.Lock()
	p.closing = true
	p.mu.Unlock()
	_ = p.stdin.Close()
	timer := time.NewTimer(closeTimeout)
	defer timer.Stop()
	select {
	case <-p.done:
	case <-timer.C:
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

// tail keeps the last max bytes written to it.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(b), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(bytes.ToValidUTF8(t.buf, nil)))
}
