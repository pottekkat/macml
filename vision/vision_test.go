package vision_test

import (
	"context"
	"errors"
	"image"
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/vision"
)

func newClient(t *testing.T) *vision.Client {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		_, err := vision.NewClient(t.Context(), &macml.Config{CacheDir: t.TempDir()})
		if !errors.Is(err, macml.ErrUnsupportedPlatform) {
			t.Fatalf("NewClient: got %v, want ErrUnsupportedPlatform", err)
		}
		t.Skip("Vision needs macOS on Apple silicon")
	}
	c, err := vision.NewClient(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// near reports whether two rectangles are within tol pixels on every side.
func near(a, b image.Rectangle, tol int) bool {
	d := func(x, y int) bool { return x-y <= tol && y-x <= tol }
	return d(a.Min.X, b.Min.X) && d(a.Min.Y, b.Min.Y) && d(a.Max.X, b.Max.X) && d(a.Max.Y, b.Max.Y)
}

var hello = []vision.TextLine{
	{Text: "Hello from macml", Bounds: image.Rect(41, 55, 398, 92)},
	{Text: "The quick brown fox", Bounds: image.Rect(37, 145, 450, 190)},
}

func checkHello(t *testing.T, res *vision.TextResult) {
	t.Helper()
	if res.Size != image.Pt(800, 240) {
		t.Errorf("Size = %v, want (800,240)", res.Size)
	}
	if len(res.Lines) != len(hello) {
		t.Errorf("got %d lines, want %d: %+v", len(res.Lines), len(hello), res.Lines)
		return
	}
	for i, want := range hello {
		got := res.Lines[i]
		if got.Text != want.Text {
			t.Errorf("line %d: Text = %q, want %q", i, got.Text, want.Text)
		}
		if !near(got.Bounds, want.Bounds, 8) {
			t.Errorf("line %d: Bounds = %v, want about %v", i, got.Bounds, want.Bounds)
		}
		if got.Confidence <= 0 || got.Confidence > 1 {
			t.Errorf("line %d: Confidence = %v, want (0, 1]", i, got.Confidence)
		}
	}
}

func TestRecognizeText(t *testing.T) {
	c := newClient(t)
	for _, level := range []vision.Level{vision.LevelAccurate, vision.LevelFast} {
		t.Run(level.String(), func(t *testing.T) {
			res, err := c.RecognizeText(t.Context(), "testdata/hello.png", &vision.TextOptions{Level: level})
			if err != nil {
				t.Fatal(err)
			}
			checkHello(t, res)
		})
	}
}

func TestRecognizeTextOrientation(t *testing.T) {
	c := newClient(t)
	res, err := c.RecognizeText(t.Context(), "testdata/rotated.jpg", nil)
	if err != nil {
		t.Fatal(err)
	}
	checkHello(t, res)
}

func TestRecognizeTextBytes(t *testing.T) {
	c := newClient(t)
	b, err := os.ReadFile("testdata/hello.png")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.RecognizeTextBytes(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkHello(t, res)
}

func TestRecognizeTextOptions(t *testing.T) {
	c := newClient(t)
	res, err := c.RecognizeText(t.Context(), "testdata/hello.png", &vision.TextOptions{
		Languages:                 []string{"en-GB", "fr"},
		DisableLanguageCorrection: true,
		CustomWords:               []string{"macml"},
		MinTextHeight:             0.1,
	})
	if err != nil {
		t.Fatal(err)
	}
	checkHello(t, res)
}

func TestRecognizeTextBlank(t *testing.T) {
	c := newClient(t)
	res, err := c.RecognizeText(t.Context(), "testdata/blank.png", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Size != image.Pt(64, 64) || len(res.Lines) != 0 {
		t.Errorf("got %+v, want a 64x64 image with no lines", res)
	}
}

func TestRecognizeTextInvalid(t *testing.T) {
	c := newClient(t)
	tests := []struct {
		name string
		call func() (*vision.TextResult, error)
	}{
		{"missing file", func() (*vision.TextResult, error) {
			return c.RecognizeText(t.Context(), "testdata/missing.png", nil)
		}},
		{"not an image", func() (*vision.TextResult, error) {
			return c.RecognizeText(t.Context(), "vision_test.go", nil)
		}},
		{"empty path", func() (*vision.TextResult, error) {
			return c.RecognizeText(t.Context(), "", nil)
		}},
		{"empty bytes", func() (*vision.TextResult, error) {
			return c.RecognizeTextBytes(t.Context(), nil, nil)
		}},
		{"garbage bytes", func() (*vision.TextResult, error) {
			return c.RecognizeTextBytes(t.Context(), []byte("not an image"), nil)
		}},
		{"unsupported language", func() (*vision.TextResult, error) {
			return c.RecognizeText(t.Context(), "testdata/hello.png", &vision.TextOptions{Languages: []string{"xx"}})
		}},
		{"unknown level", func() (*vision.TextResult, error) {
			return c.RecognizeText(t.Context(), "testdata/hello.png", &vision.TextOptions{Level: 7})
		}},
		{"text height", func() (*vision.TextResult, error) {
			return c.RecognizeText(t.Context(), "testdata/hello.png", &vision.TextOptions{MinTextHeight: 2})
		}},
		{"text height NaN", func() (*vision.TextResult, error) {
			return c.RecognizeText(t.Context(), "testdata/hello.png", &vision.TextOptions{MinTextHeight: math.NaN()})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.call(); !errors.Is(err, macml.ErrInvalidInput) {
				t.Errorf("got %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestRecognizeTextConcurrent(t *testing.T) {
	c := newClient(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			res, err := c.RecognizeText(t.Context(), "testdata/hello.png", &vision.TextOptions{Level: vision.LevelFast})
			if err != nil {
				t.Error(err)
				return
			}
			checkHello(t, res)
		})
	}
	wg.Wait()
}

func TestRecognizeTextCancelled(t *testing.T) {
	c := newClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.RecognizeText(ctx, "testdata/hello.png", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want Canceled", err)
	}
}

func TestTextLanguages(t *testing.T) {
	c := newClient(t)
	for _, level := range []vision.Level{vision.LevelAccurate, vision.LevelFast} {
		langs, err := c.TextLanguages(t.Context(), level)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(langs, "en") {
			t.Errorf("%v: %v does not contain en", level, langs)
		}
		if !slices.IsSorted(langs) {
			t.Errorf("%v: %v is not sorted", level, langs)
		}
	}
}

func TestClosed(t *testing.T) {
	c := newClient(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RecognizeText(t.Context(), "testdata/hello.png", nil); !errors.Is(err, macml.ErrClosed) {
		t.Errorf("got %v, want ErrClosed", err)
	}
}

func TestLevelString(t *testing.T) {
	for level, want := range map[vision.Level]string{
		vision.LevelAccurate: "accurate",
		vision.LevelFast:     "fast",
		7:                    "Level(7)",
	} {
		if got := level.String(); got != want {
			t.Errorf("Level(%d).String() = %q, want %q", int(level), got, want)
		}
	}
}
