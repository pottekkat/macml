package helper

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pottekkat/macml"
)

// The test binary doubles as a fake helper when fakeEnv is set. Its
// behavior is chosen by the method name of each request.
const (
	fakeEnv         = "MACML_FAKE_HELPER"
	fakeProtocolEnv = "MACML_FAKE_PROTOCOL"
	fakeInitEnv     = "MACML_FAKE_INIT"
	fakeMarkEnv     = "MACML_FAKE_MARK"
)

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) == "1" {
		fakeHelper()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeConfig returns a config that runs the test binary as a fake helper.
func fakeConfig(t *testing.T) *macml.Config {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "1")
	t.Setenv(fakeMarkEnv, t.TempDir())
	// The race detector waits a second before a process exits by default.
	t.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	return &macml.Config{HelperPath: exe}
}

// waitMark waits until the fake helper has received a request that it
// never answers, such as "hang".
func waitMark(t *testing.T, name string) {
	t.Helper()
	path := filepath.Join(os.Getenv(fakeMarkEnv), name)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func mark(name string) {
	_ = os.WriteFile(filepath.Join(os.Getenv(fakeMarkEnv), name), nil, 0o600)
}

type fakeRequest struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

func fakeHelper() {
	var mu sync.Mutex
	write := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		mu.Lock()
		defer mu.Unlock()
		os.Stdout.Write(append(b, '\n'))
	}
	reply := func(id int64, result any) {
		write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	fail := func(id int64, code int, msg string, data any) {
		e := map[string]any{"code": code, "message": msg}
		if data != nil {
			e["data"] = data
		}
		write(map[string]any{"jsonrpc": "2.0", "id": id, "error": e})
	}

	var cancelMu sync.Mutex
	cancels := map[int64]chan struct{}{}
	cancelled := func(id int64) chan struct{} {
		cancelMu.Lock()
		defer cancelMu.Unlock()
		ch, ok := cancels[id]
		if !ok {
			ch = make(chan struct{})
			cancels[id] = ch
		}
		return ch
	}

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(nil, maxMessageSize)
	for sc.Scan() {
		var req fakeRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			fail(0, -32700, "malformed message", nil)
			continue
		}
		switch req.Method {
		case "initialize":
			if os.Getenv(fakeInitEnv) == "hang" {
				mark("initialize")
				continue
			}
			v := 1
			if s := os.Getenv(fakeProtocolEnv); s != "" {
				v, _ = strconv.Atoi(s)
			}
			reply(req.ID, initializeResult{ProtocolVersion: v, Version: "fake"})
		case "$/cancelRequest":
			var p cancelParams
			_ = json.Unmarshal(req.Params, &p)
			close(cancelled(p.ID))
		case "echo":
			reply(req.ID, req.Params)
		case "pid":
			reply(req.ID, os.Getpid())
		case "wait":
			// Replies only after a cancel, like a helper finishing a
			// cancelled request.
			go func(id int64) {
				<-cancelled(id)
				fail(id, -32800, "request cancelled", nil)
			}(req.ID)
		case "hang":
			mark("hang")
		case "invalid":
			fail(req.ID, 1000, "bad input", nil)
		case "framework":
			fail(req.ID, 1002, "the operation failed", map[string]any{"domain": "com.apple.Vision", "code": 9})
		case "crash":
			fmt.Fprintln(os.Stderr, "fatal error: boom")
			os.Exit(3)
		case "garbage":
			mu.Lock()
			os.Stdout.WriteString("not json\n")
			mu.Unlock()
		case "badResult":
			reply(req.ID, "a string")
		case "nullResult":
			reply(req.ID, nil)
		case "noResult":
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID})
		case "closeStdout":
			os.Stdout.Close()
			time.Sleep(time.Hour)
		case "ignoreEOF":
			// Keep running after stdin closes so Close has to kill.
			reply(req.ID, nil)
			for sc.Scan() {
			}
			time.Sleep(time.Hour)
		default:
			fail(req.ID, -32601, "unknown method "+req.Method, nil)
		}
	}
}
