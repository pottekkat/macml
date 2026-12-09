package nl_test

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/nl"
)

func newClient(t *testing.T) *nl.Client {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		_, err := nl.NewClient(t.Context(), &macml.Config{CacheDir: t.TempDir()})
		if !errors.Is(err, macml.ErrUnsupportedPlatform) {
			t.Fatalf("NewClient: got %v, want ErrUnsupportedPlatform", err)
		}
		t.Skip("Natural Language needs macOS on Apple silicon")
	}
	c, err := nl.NewClient(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestDetectLanguage(t *testing.T) {
	c := newClient(t)
	tests := []struct{ text, want string }{
		{"ഇത് മലയാളമാണ്", "ml"},
		{"Hello world, this is a test.", "en"},
		{"Das ist gut", "de"},
		{"Bonjour", "fr"},
		{"这是一个测试", "zh-Hans"},
	}
	for _, tt := range tests {
		got, err := c.DetectLanguage(t.Context(), tt.text)
		if err != nil {
			t.Fatal(err)
		}
		if got.Tag != tt.want || got.Confidence <= 0 || got.Confidence > 1 {
			t.Errorf("DetectLanguage(%q) = %+v, want %s", tt.text, got, tt.want)
		}
	}
}

func TestDetectLanguageNone(t *testing.T) {
	c := newClient(t)
	for _, text := range []string{"", "12345"} {
		if _, err := c.DetectLanguage(t.Context(), text); !errors.Is(err, macml.ErrInvalidInput) {
			t.Errorf("DetectLanguage(%q): got %v, want ErrInvalidInput", text, err)
		}
	}
}

func TestLanguageHypotheses(t *testing.T) {
	c := newClient(t)
	langs, err := c.LanguageHypotheses(t.Context(), "Bonjour", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(langs) == 0 || len(langs) > 3 || langs[0].Tag != "fr" {
		t.Fatalf("got %+v, want up to 3 languages with fr first", langs)
	}
	if !slices.IsSortedFunc(langs, func(a, b nl.Language) int {
		switch {
		case a.Confidence > b.Confidence:
			return -1
		case a.Confidence < b.Confidence:
			return 1
		}
		return 0
	}) {
		t.Errorf("not sorted by confidence: %+v", langs)
	}
	if _, err := c.LanguageHypotheses(t.Context(), "Bonjour", 0); !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("n = 0: got %v, want ErrInvalidInput", err)
	}
}

func TestEntities(t *testing.T) {
	c := newClient(t)
	text := "Anu met Rahul Kumar at the Koramangala office of Infosys in Bengaluru."
	got, err := c.Entities(t.Context(), text, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		text string
		kind nl.EntityKind
	}{
		{"Anu", nl.EntityPerson},
		{"Rahul Kumar", nl.EntityPerson},
		{"Koramangala", nl.EntityPlace},
		{"Infosys", nl.EntityOrganization},
		{"Bengaluru", nl.EntityPlace},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %d entities", got, len(want))
	}
	for i, e := range got {
		if e.Text != want[i].text || e.Kind != want[i].kind {
			t.Errorf("entity %d = %q %v, want %q %v", i, e.Text, e.Kind, want[i].text, want[i].kind)
		}
		if text[e.Start:e.End] != e.Text {
			t.Errorf("entity %d: text[%d:%d] = %q, want %q", i, e.Start, e.End, text[e.Start:e.End], e.Text)
		}
	}
}

func TestEntitiesFrench(t *testing.T) {
	c := newClient(t)
	for _, lang := range []string{"fr", "fr-CA", ""} {
		got, err := c.Entities(t.Context(), "Emmanuel Macron a visité Marseille avec Renault.", lang)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(got, func(e nl.Entity) bool { return e.Text == "Marseille" && e.Kind == nl.EntityPlace }) {
			t.Errorf("language %q: got %+v, want Marseille as a place", lang, got)
		}
	}
}

func TestEntitiesUnavailable(t *testing.T) {
	c := newClient(t)
	_, err := c.Entities(t.Context(), "രാഹുൽ കൊച്ചിയിൽ താമസിക്കുന്നു.", "")
	if !errors.Is(err, macml.ErrUnavailable) {
		t.Errorf("got %v, want ErrUnavailable", err)
	}
	if _, err := c.Entities(t.Context(), "12345", ""); !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("undetectable language: got %v, want ErrInvalidInput", err)
	}
}

func TestEntitiesEmpty(t *testing.T) {
	c := newClient(t)
	got, err := c.Entities(t.Context(), "", "")
	if err != nil || got != nil {
		t.Errorf("got %v, %v, want nil, nil", got, err)
	}
}

func TestInvalidUTF8(t *testing.T) {
	c := newClient(t)
	text := "Maria \xff met John"
	if _, err := c.Entities(t.Context(), text, "en"); !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("Entities: got %v, want ErrInvalidInput", err)
	}
	if _, err := c.Tokenize(t.Context(), text, nl.UnitWord); !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("Tokenize: got %v, want ErrInvalidInput", err)
	}
}

func TestTokenize(t *testing.T) {
	c := newClient(t)
	tests := []struct {
		text string
		unit nl.Unit
		want []string
	}{
		{"Don't stop. It's 3.5 km to São Paulo!", nl.UnitWord, []string{"Don't", "stop", "It's", "3.5", "km", "to", "São", "Paulo"}},
		{"രാഹുൽ കൊച്ചിയിൽ താമസിക്കുന്നു. ഇത് നല്ലതാണ്.", nl.UnitSentence, []string{"രാഹുൽ കൊച്ചിയിൽ താമസിക്കുന്നു.", "ഇത് നല്ലതാണ്."}},
		{"First paragraph.\n\nSecond one.\n", nl.UnitParagraph, []string{"First paragraph.", "Second one."}},
		{"", nl.UnitWord, nil},
	}
	for _, tt := range tests {
		tokens, err := c.Tokenize(t.Context(), tt.text, tt.unit)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, tok := range tokens {
			if tt.text[tok.Start:tok.End] != tok.Text {
				t.Errorf("text[%d:%d] = %q, want %q", tok.Start, tok.End, tt.text[tok.Start:tok.End], tok.Text)
			}
			got = append(got, tok.Text)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("Tokenize(%q, %v) = %q, want %q", tt.text, tt.unit, got, tt.want)
		}
	}
	if _, err := c.Tokenize(t.Context(), "hi", nl.Unit(7)); !errors.Is(err, macml.ErrInvalidInput) {
		t.Errorf("unknown unit: got %v, want ErrInvalidInput", err)
	}
}

func TestConcurrent(t *testing.T) {
	c := newClient(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			lang, err := c.DetectLanguage(t.Context(), "Esto está en español")
			if err != nil {
				t.Error(err)
				return
			}
			if lang.Tag != "es" {
				t.Errorf("DetectLanguage = %q, want es", lang.Tag)
			}
			tokens, err := c.Tokenize(t.Context(), "one two three", nl.UnitWord)
			if err != nil {
				t.Error(err)
				return
			}
			if len(tokens) != 3 {
				t.Errorf("Tokenize returned %d tokens, want 3", len(tokens))
			}
		})
	}
	wg.Wait()
}

func TestCancelled(t *testing.T) {
	c := newClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.DetectLanguage(ctx, "Bonjour"); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestClosed(t *testing.T) {
	c := newClient(t)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DetectLanguage(t.Context(), "Bonjour"); !errors.Is(err, macml.ErrClosed) {
		t.Errorf("got %v, want ErrClosed", err)
	}
}

func TestStrings(t *testing.T) {
	tests := []struct {
		s    interface{ String() string }
		want string
	}{
		{nl.EntityPerson, "person"},
		{nl.EntityPlace, "place"},
		{nl.EntityOrganization, "organization"},
		{nl.EntityKind(9), "EntityKind(9)"},
		{nl.UnitWord, "word"},
		{nl.UnitSentence, "sentence"},
		{nl.UnitParagraph, "paragraph"},
		{nl.Unit(9), "Unit(9)"},
	}
	for _, tt := range tests {
		if got := tt.s.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}
