package speech_test

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/speech"
)

func newClient(t *testing.T) *speech.Client {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		_, err := speech.NewClient(t.Context(), &macml.Config{CacheDir: t.TempDir()})
		if !errors.Is(err, macml.ErrUnsupportedPlatform) {
			t.Fatalf("NewClient: got %v, want ErrUnsupportedPlatform", err)
		}
		t.Skip("Speech needs macOS on Apple silicon")
	}
	c, err := speech.NewClient(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// requireInstalled skips the test unless locale's model is installed.
func requireInstalled(t *testing.T, c *speech.Client, locale string) {
	t.Helper()
	s, err := c.Status(t.Context(), locale)
	if err != nil {
		t.Fatal(err)
	}
	if s != speech.StatusInstalled {
		t.Skipf("the %s model is %v; install it with Client.Install", locale, s)
	}
}

func TestTranscribe(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, "en-US")
	tr, err := c.Transcribe(t.Context(), "testdata/en.m4a", "en-US")
	if err != nil {
		t.Fatal(err)
	}
	want := "The quick brown fox jumps over the lazy dog. It is a sunny day in the park."
	if tr.Text != want {
		t.Errorf("Text = %q, want %q", tr.Text, want)
	}
	if tr.Locale != "en-US" {
		t.Errorf("Locale = %q, want en-US", tr.Locale)
	}
	if len(tr.Segments) == 0 {
		t.Fatal("no segments")
	}
	var words []string
	var prev speech.Word
	for _, s := range tr.Segments {
		if s.Start > s.End {
			t.Errorf("segment %q: Start %v > End %v", s.Text, s.Start, s.End)
		}
		for _, w := range s.Words {
			if w.Start < prev.End || w.Start > w.End || w.Start < s.Start || w.End > s.End {
				t.Errorf("word %q: [%v, %v] out of order or outside segment [%v, %v]", w.Text, w.Start, w.End, s.Start, s.End)
			}
			if w.Confidence <= 0 || w.Confidence > 1 {
				t.Errorf("word %q: Confidence = %v", w.Text, w.Confidence)
			}
			words = append(words, w.Text)
			prev = w
		}
	}
	if got := strings.Join(words, " "); got != want {
		t.Errorf("words = %q, want %q", got, want)
	}
	if end := tr.Segments[len(tr.Segments)-1].End; end.Seconds() < 4 || end.Seconds() > 5 {
		t.Errorf("last segment ends at %v, want about 4.4s", end)
	}
}

func TestTranscribeFrench(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, "fr")
	tr, err := c.Transcribe(t.Context(), "testdata/fr.m4a", "fr")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(tr.Text), "café") {
		t.Errorf("Text = %q, want it to contain café", tr.Text)
	}
	if !strings.HasPrefix(tr.Locale, "fr-") {
		t.Errorf("Locale = %q, want a French locale", tr.Locale)
	}
}

func TestTranscribeSilence(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, "en-US")
	path := filepath.Join(t.TempDir(), "silence.wav")
	if err := os.WriteFile(path, silentWAV(2), 0o600); err != nil {
		t.Fatal(err)
	}
	tr, err := c.Transcribe(t.Context(), path, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Text != "" || len(tr.Segments) != 0 {
		t.Errorf("got %q with %d segments, want nothing", tr.Text, len(tr.Segments))
	}
}

func TestTranscribeEmpty(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, "en-US")
	path := filepath.Join(t.TempDir(), "empty.wav")
	if err := os.WriteFile(path, silentWAV(0), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	tr, err := c.Transcribe(ctx, path, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Text != "" || len(tr.Segments) != 0 {
		t.Errorf("got %q with %d segments, want nothing", tr.Text, len(tr.Segments))
	}
}

func TestTranscribeInvalid(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, "en-US")
	notAudio := filepath.Join(t.TempDir(), "notes.wav")
	if err := os.WriteFile(notAudio, []byte("not audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, path, locale string
		want               error
	}{
		{"empty path", "", "en-US", macml.ErrInvalidInput},
		{"missing file", "testdata/missing.m4a", "en-US", macml.ErrInvalidInput},
		{"not audio", notAudio, "en-US", macml.ErrInvalidInput},
		{"unknown locale", "testdata/en.m4a", "xx", macml.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := c.Transcribe(t.Context(), tt.path, tt.locale)
			if !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestTranscribeNotInstalled(t *testing.T) {
	c := newClient(t)
	locales, err := c.Locales(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range locales {
		s, err := c.Status(t.Context(), l)
		if err != nil {
			t.Fatal(err)
		}
		if s != speech.StatusSupported {
			continue
		}
		_, err = c.Transcribe(t.Context(), "testdata/en.m4a", l)
		if !errors.Is(err, macml.ErrUnavailable) {
			t.Errorf("%s: got %v, want ErrUnavailable", l, err)
		}
		return
	}
	t.Skip("every supported locale is installed")
}

func TestTranscribeConcurrent(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, "en-US")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			tr, err := c.Transcribe(t.Context(), "testdata/en.m4a", "en-US")
			if err != nil {
				t.Error(err)
				return
			}
			if !strings.Contains(tr.Text, "lazy dog") {
				t.Errorf("Text = %q", tr.Text)
			}
		})
	}
	wg.Wait()
}

func TestTranscribeCancelled(t *testing.T) {
	c := newClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.Transcribe(ctx, "testdata/en.m4a", "en-US")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestStatus(t *testing.T) {
	c := newClient(t)
	tests := []struct {
		locale string
		want   []speech.Status
	}{
		{"xx", []speech.Status{speech.StatusUnsupported}},
		{"en-US", []speech.Status{speech.StatusSupported, speech.StatusDownloading, speech.StatusInstalled}},
		{"", []speech.Status{speech.StatusUnsupported, speech.StatusSupported, speech.StatusDownloading, speech.StatusInstalled}},
	}
	for _, tt := range tests {
		got, err := c.Status(t.Context(), tt.locale)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(tt.want, got) {
			t.Errorf("Status(%q) = %v, want one of %v", tt.locale, got, tt.want)
		}
	}
}

func TestInstallInvalid(t *testing.T) {
	c := newClient(t)
	if err := c.Install(t.Context(), "xx"); !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("got %v, want ErrInvalidInput", err)
	}
}

func TestInstallInstalled(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, "en-US")
	if err := c.Install(t.Context(), "en-US"); err != nil {
		t.Fatal(err)
	}
}

func TestLocales(t *testing.T) {
	c := newClient(t)
	locales, err := c.Locales(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"en-US", "fr-FR", "ja-JP"} {
		if !slices.Contains(locales, want) {
			t.Errorf("Locales() is missing %s: %v", want, locales)
		}
	}
	if !slices.IsSorted(locales) {
		t.Errorf("Locales() is not sorted: %v", locales)
	}
}

func TestClosed(t *testing.T) {
	c := newClient(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Locales(t.Context()); !errors.Is(err, macml.ErrClosed) {
		t.Errorf("got %v, want ErrClosed", err)
	}
}

func TestStatusString(t *testing.T) {
	tests := map[speech.Status]string{
		speech.StatusUnsupported: "unsupported",
		speech.StatusSupported:   "supported",
		speech.StatusDownloading: "downloading",
		speech.StatusInstalled:   "installed",
		speech.Status(9):         "Status(9)",
	}
	for s, want := range tests {
		if got := s.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", int(s), got, want)
		}
	}
}

// silentWAV returns two seconds of silence as a 16 kHz mono 16-bit WAV file.
// silentWAV returns a 16 kHz mono WAV file with seconds of silence.
func silentWAV(seconds int) []byte {
	const rate = 16000
	n := uint32(rate * 2 * seconds)
	le := binary.LittleEndian
	b := append([]byte("RIFF"), make([]byte, 4)...)
	le.PutUint32(b[4:], 36+n)
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint32(b, rate)
	b = le.AppendUint32(b, rate*2)
	b = le.AppendUint16(b, 2)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, n)
	return append(b, make([]byte, n)...)
}
