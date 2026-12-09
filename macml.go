package macml

import "errors"

// Config configures how a client starts its helper. A nil *Config is valid
// and uses the defaults.
type Config struct {
	// HelperPath is an absolute path to a helper executable to run instead of
	// the embedded one. If empty, the MACML_HELPER_PATH environment variable
	// is used, and if that is empty too, the embedded helper.
	HelperPath string

	// CacheDir is the directory the embedded helper is written to before it
	// runs. The default is a "macml" directory in [os.UserCacheDir].
	CacheDir string
}

var (
	// ErrUnsupportedPlatform means there is no embedded helper for this
	// operating system and architecture.
	ErrUnsupportedPlatform = errors.New("macml: unsupported platform")

	// ErrInvalidInput means the framework rejected the input, for example
	// a file that does not exist or an unsupported language.
	ErrInvalidInput = errors.New("macml: invalid input")

	// ErrUnavailable means the framework or model is not available on this
	// Mac, for example because a translation language is not downloaded.
	ErrUnavailable = errors.New("macml: unavailable")

	// ErrFramework means the Apple framework returned an error. The *Error
	// in the chain has the framework's error domain and code.
	ErrFramework = errors.New("macml: framework error")

	// ErrHelper means the helper process failed: it could not start, it
	// exited, or it broke the protocol. If the helper exited, the next call
	// starts a new one.
	ErrHelper = errors.New("macml: helper failed")

	// ErrClosed means the client was closed.
	ErrClosed = errors.New("macml: client closed")
)

// Code classifies an [Error].
type Code int

// Codes below zero are protocol errors between Go and the helper.
const (
	CodeInvalidInput Code = 1000
	CodeUnavailable  Code = 1001
	CodeFramework    Code = 1002
)

// Error is an error reported by the helper. Use [errors.Is] with the
// sentinel errors to check its kind, and [errors.AsType] to read the details.
type Error struct {
	// Op is the helper method that failed, such as "vision.recognizeText".
	Op string

	Code    Code
	Message string

	// Domain and FrameworkCode identify the underlying NSError when Code is
	// CodeFramework, for example "com.apple.Vision" and 9.
	Domain        string
	FrameworkCode int
}

func (e *Error) Error() string {
	return "macml: " + e.Op + ": " + e.Message
}

// Is reports whether e is of the kind that target names: [ErrInvalidInput],
// [ErrUnavailable], [ErrFramework], or [ErrHelper] for protocol errors.
func (e *Error) Is(target error) bool {
	switch target {
	case ErrInvalidInput:
		return e.Code == CodeInvalidInput
	case ErrUnavailable:
		return e.Code == CodeUnavailable
	case ErrFramework:
		return e.Code == CodeFramework
	case ErrHelper:
		return e.Code < 0
	}
	return false
}
