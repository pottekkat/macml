package translate_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/translate"
)

func newClient(t *testing.T) *translate.Client {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		_, err := translate.NewClient(t.Context(), &macml.Config{CacheDir: t.TempDir()})
		if !errors.Is(err, macml.ErrUnsupportedPlatform) {
			t.Fatalf("NewClient: got %v, want ErrUnsupportedPlatform", err)
		}
		t.Skip("Translation needs macOS on Apple silicon")
	}
	c, err := translate.NewClient(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// requireInstalled skips the test unless every pair is ready to translate.
func requireInstalled(t *testing.T, c *translate.Client, pairs ...[2]string) {
	t.Helper()
	for _, p := range pairs {
		s, err := c.Status(t.Context(), p[0], p[1], nil)
		if err != nil {
			t.Fatal(err)
		}
		if s != translate.StatusInstalled {
			t.Skipf("%s to %s is %v; download it in System Settings", p[0], p[1], s)
		}
	}
}

func TestTranslate(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, [2]string{"en", "es"})
	res, err := c.Translate(t.Context(), "Where is the station?", "en", "es", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(res.Text), "estación") {
		t.Errorf("Text = %q, want it to contain %q", res.Text, "estación")
	}
	if res.Source != "en" || res.Target != "es" {
		t.Errorf("Source, Target = %q, %q, want en, es", res.Source, res.Target)
	}
}

func TestTranslateDetect(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, [2]string{"fr", "en"})
	res, err := c.Translate(t.Context(), "Où est la gare ? Je dois prendre le train de midi.", "", "en", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "fr" {
		t.Errorf("Source = %q, want fr", res.Source)
	}
	if !strings.Contains(strings.ToLower(res.Text), "station") {
		t.Errorf("Text = %q, want it to contain %q", res.Text, "station")
	}
}

func TestTranslateAll(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, [2]string{"fr", "en"}, [2]string{"de", "en"})
	texts := []string{
		"Bonjour, comment allez-vous aujourd'hui ?",
		"Guten Morgen, wie geht es dir heute?",
		"This sentence is already in English.",
		"Merci beaucoup pour votre aide.",
	}
	res, err := c.TranslateAll(t.Context(), texts, "", "en", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != len(texts) {
		t.Fatalf("got %d results, want %d", len(res), len(texts))
	}
	for i, want := range []string{"fr", "de", "en", "fr"} {
		if res[i].Source != want || res[i].Target != "en" {
			t.Errorf("result %d: Source, Target = %q, %q, want %q, en", i, res[i].Source, res[i].Target, want)
		}
	}
	if res[2].Text != texts[2] {
		t.Errorf("result 2: Text = %q, want it unchanged", res[2].Text)
	}
	if !strings.Contains(strings.ToLower(res[3].Text), "thank") {
		t.Errorf("result 3: Text = %q, want it to contain %q", res[3].Text, "thank")
	}
}

func TestTranslateAllEmpty(t *testing.T) {
	c := newClient(t)
	res, err := c.TranslateAll(t.Context(), nil, "en", "es", nil)
	if err != nil || res != nil {
		t.Errorf("TranslateAll(nil) = %v, %v, want nil, nil", res, err)
	}
}

func TestTranslateInvalid(t *testing.T) {
	c := newClient(t)
	tests := []struct {
		name                 string
		text, source, target string
		opts                 *translate.Options
	}{
		{"empty text", "", "en", "es", nil},
		{"empty target", "Hello", "en", "", nil},
		{"unsupported pair", "Hello", "en", "ml", nil},
		{"unknown source", "Hello", "xx", "en", nil},
		{"unknown target", "Hello", "en", "xx", nil},
		{"undetectable", "12345 67890", "", "en", nil},
		{"unknown strategy", "Hello", "en", "es", &translate.Options{Strategy: 7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := c.Translate(t.Context(), tt.text, tt.source, tt.target, tt.opts)
			if !errors.Is(err, macml.ErrInvalidInput) {
				t.Errorf("got %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestLowLatency(t *testing.T) {
	c := newClient(t)
	opts := &translate.Options{Strategy: translate.StrategyLowLatency}
	langs, err := c.Languages(t.Context(), opts)
	if errors.Is(err, macml.ErrUnavailable) {
		t.Skip("the low latency strategy needs macOS 26.4")
	}
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(langs, "de") {
		t.Fatalf("Languages = %v, want it to contain de", langs)
	}
	status, err := c.Status(t.Context(), "en", "de", opts)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Translate(t.Context(), "Good morning", "en", "de", opts)
	switch status {
	case translate.StatusInstalled:
		if err != nil {
			t.Fatal(err)
		}
		if res.Target != "de" {
			t.Errorf("Target = %q, want de", res.Target)
		}
	case translate.StatusSupported:
		if !errors.Is(err, macml.ErrUnavailable) {
			t.Errorf("got %v, want ErrUnavailable for a pair that is not downloaded", err)
		}
	default:
		t.Errorf("Status = %v, want installed or supported", status)
	}
}

func TestTranslateConcurrent(t *testing.T) {
	c := newClient(t)
	requireInstalled(t, c, [2]string{"en", "ja"})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			res, err := c.Translate(t.Context(), "Good night", "en", "ja", nil)
			if err != nil {
				t.Error(err)
				return
			}
			if res.Text == "" || res.Text == "Good night" {
				t.Errorf("Text = %q, want a Japanese translation", res.Text)
			}
		})
	}
	wg.Wait()
}

func TestTranslateCancelled(t *testing.T) {
	c := newClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Translate(ctx, "Hello", "en", "es", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestStatus(t *testing.T) {
	c := newClient(t)
	tests := []struct {
		source, target string
		want           translate.Status
	}{
		{"en", "ml", translate.StatusUnsupported},
		{"en", "en", translate.StatusUnsupported},
		{"xx", "en", translate.StatusUnsupported},
	}
	for _, tt := range tests {
		got, err := c.Status(t.Context(), tt.source, tt.target, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("Status(%s, %s) = %v, want %v", tt.source, tt.target, got, tt.want)
		}
	}
	got, err := c.Status(t.Context(), "en", "es", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != translate.StatusInstalled && got != translate.StatusSupported {
		t.Errorf("Status(en, es) = %v, want installed or supported", got)
	}
	if _, err := c.Status(t.Context(), "", "es", nil); !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("empty source: got %v, want ErrInvalidInput", err)
	}
}

func TestLanguages(t *testing.T) {
	c := newClient(t)
	langs, err := c.Languages(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"en", "es", "ja", "zh"} {
		if !slices.Contains(langs, want) {
			t.Errorf("Languages = %v, want it to contain %s", langs, want)
		}
	}
	if !slices.IsSorted(langs) {
		t.Errorf("Languages = %v, want it sorted", langs)
	}
}

func TestClosed(t *testing.T) {
	c := newClient(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Translate(t.Context(), "Hello", "en", "es", nil); !errors.Is(err, macml.ErrClosed) {
		t.Errorf("got %v, want ErrClosed", err)
	}
}

func TestStrings(t *testing.T) {
	tests := []struct {
		got  string
		want string
	}{
		{translate.StrategyHighFidelity.String(), "highFidelity"},
		{translate.StrategyLowLatency.String(), "lowLatency"},
		{translate.Strategy(9).String(), "Strategy(9)"},
		{translate.StatusUnsupported.String(), "unsupported"},
		{translate.StatusSupported.String(), "supported"},
		{translate.StatusInstalled.String(), "installed"},
		{translate.Status(9).String(), "Status(9)"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
