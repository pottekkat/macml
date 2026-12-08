// Package macml runs Apple's on-device machine learning frameworks from Go.
//
// Each framework has its own package with its own client, such as
// [github.com/pottekkat/macml/vision]. A client runs a small helper program
// that calls the framework and talks to Go over standard input and output.
// The helper is embedded in this module, so programs that use macml build
// with CGO_ENABLED=0 and need no Xcode or Swift toolchain at build or run time.
//
// This package holds what the framework packages share: [Config] and the
// errors they return.
//
// macml supports macOS 26 and later on Apple silicon. On other platforms the
// packages compile, and creating a client returns [ErrUnsupportedPlatform].
package macml
