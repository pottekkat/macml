package helper

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pottekkat/macml"
)

const (
	pathEnv    = "MACML_HELPER_PATH"
	helperName = "macml-helper"
)

// resolve returns the path of the helper to run, writing the embedded helper
// to the cache directory if needed.
func resolve(cfg *macml.Config) (string, error) {
	var c macml.Config
	if cfg != nil {
		c = *cfg
	}
	path := c.HelperPath
	if path == "" {
		path = os.Getenv(pathEnv)
	}
	if path != "" {
		if !filepath.IsAbs(path) {
			return "", fmt.Errorf("macml: helper path %q is not absolute", path)
		}
		return path, nil
	}
	if len(embedded) == 0 {
		return "", macml.ErrUnsupportedPlatform
	}
	dir := c.CacheDir
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("macml: find cache directory: %w", err)
		}
		dir = filepath.Join(base, "macml")
	}
	return extract(dir, embedded)
}

// extract writes bin to dir/<hash>/macml-helper unless an identical file is
// already there, and returns its path. The file is written under a temporary
// name and renamed into place, so a running helper is never modified and
// concurrent extractions do not conflict.
func extract(dir string, bin []byte) (string, error) {
	sum := sha256.Sum256(bin)
	name := filepath.Join(hex.EncodeToString(sum[:8]), helperName)
	path := filepath.Join(dir, name)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("macml: create cache directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("macml: open cache directory: %w", err)
	}
	defer root.Close()

	ok, err := matches(root, name, sum)
	if err != nil {
		return "", fmt.Errorf("macml: check helper: %w", err)
	}
	if ok {
		return path, nil
	}
	if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return "", fmt.Errorf("macml: create helper directory: %w", err)
	}
	tmp := filepath.Join(filepath.Dir(name), "."+helperName+"-"+rand.Text())
	if err := writeFile(root, tmp, bin); err != nil {
		_ = root.Remove(tmp)
		return "", fmt.Errorf("macml: write helper: %w", err)
	}
	if err := root.Rename(tmp, name); err != nil {
		_ = root.Remove(tmp)
		return "", fmt.Errorf("macml: write helper: %w", err)
	}
	return path, nil
}

// matches reports whether name is a regular executable file with the
// given hash.
func matches(root *os.Root, name string, sum [sha256.Size]byte) (bool, error) {
	fi, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o100 == 0 {
		return false, nil
	}
	b, err := root.ReadFile(name)
	if err != nil {
		return false, err
	}
	got := sha256.Sum256(b)
	return bytes.Equal(got[:], sum[:]), nil
}

func writeFile(root *os.Root, name string, b []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o500)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
