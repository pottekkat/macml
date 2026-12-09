package helper

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/pottekkat/macml"
)

var testBin = []byte("#!/bin/sh\nexit 0\n")

func TestExtract(t *testing.T) {
	dir := t.TempDir()
	path, err := extract(dir, testBin)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(path)) != dir || filepath.Base(path) != helperName {
		t.Errorf("path = %s, want %s/<hash>/%s", path, dir, helperName)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, testBin) {
		t.Error("extracted file differs from the embedded helper")
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o500 {
		t.Errorf("file mode = %v, want 0500", fi.Mode().Perm())
	}
	di, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if di.Mode().Perm() != 0o700 {
		t.Errorf("directory mode = %v, want 0700", di.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("helper directory has %d entries, want 1", len(entries))
	}
}

func TestExtractReuses(t *testing.T) {
	dir := t.TempDir()
	path, err := extract(dir, testBin)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := extract(dir, testBin); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(old) {
		t.Error("an up-to-date helper was rewritten")
	}
}

func TestExtractReplaces(t *testing.T) {
	tests := map[string]func(t *testing.T, path string){
		"corrupt": func(t *testing.T, path string) {
			t.Helper()
			if err := os.Chmod(path, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("tampered"), 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"not executable": func(t *testing.T, path string) {
			t.Helper()
			if err := os.Chmod(path, 0o400); err != nil {
				t.Fatal(err)
			}
		},
		"symlink": func(t *testing.T, path string) {
			t.Helper()
			other := filepath.Join(t.TempDir(), "other")
			if err := os.WriteFile(other, testBin, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(other, path); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, damage := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path, err := extract(dir, testBin)
			if err != nil {
				t.Fatal(err)
			}
			damage(t, path)
			if _, err := extract(dir, testBin); err != nil {
				t.Fatal(err)
			}
			fi, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o500 {
				t.Errorf("mode = %v, want a regular 0500 file", fi.Mode())
			}
			if b, _ := os.ReadFile(path); !bytes.Equal(b, testBin) {
				t.Error("helper was not restored")
			}
		})
	}
}

func TestExtractConcurrent(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := extract(dir, testBin); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	path, err := extract(dir, testBin)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("helper directory has %d entries, want 1", len(entries))
	}
}

func TestResolveEmbedded(t *testing.T) {
	t.Setenv(pathEnv, "")
	dir := t.TempDir()
	path, err := resolve(&macml.Config{CacheDir: dir})
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		if !errors.Is(err, macml.ErrUnsupportedPlatform) {
			t.Errorf("got %v, want ErrUnsupportedPlatform", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, embedded) {
		t.Error("extracted helper differs from the embedded one")
	}
}

func TestResolveRelativeCacheDir(t *testing.T) {
	if len(embedded) == 0 {
		t.Skip("no embedded helper on this platform")
	}
	t.Setenv(pathEnv, "")
	t.Chdir(t.TempDir())
	path, err := resolve(&macml.Config{CacheDir: "cache"})
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(path) {
		t.Errorf("resolve = %q, want an absolute path", path)
	}
}

func TestResolvePrecedence(t *testing.T) {
	t.Setenv(pathEnv, "/from/env")
	path, err := resolve(&macml.Config{HelperPath: "/from/config"})
	if err != nil || path != "/from/config" {
		t.Errorf("resolve = %q, %v; want the config path", path, err)
	}
	path, err = resolve(nil)
	if err != nil || path != "/from/env" {
		t.Errorf("resolve = %q, %v; want the environment path", path, err)
	}
}
