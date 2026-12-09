// Package nl analyzes text with Apple's Natural Language framework: it
// detects languages, finds the names of people, places and organizations,
// and splits text into words, sentences and paragraphs.
package nl

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/internal/helper"
)

// Client analyzes text. It is safe for concurrent use. Call Close to stop its
// helper process.
type Client struct {
	helper *helper.Client
}

// NewClient starts a client. ctx bounds only the startup. A nil cfg uses the
// defaults.
func NewClient(ctx context.Context, cfg *macml.Config) (*Client, error) {
	h, err := helper.Start(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Client{helper: h}, nil
}

// Close stops the client's helper process. Calls in progress return
// [macml.ErrClosed].
func (c *Client) Close() error {
	return c.helper.Close()
}

// Language is a detected language.
type Language struct {
	// Tag is a BCP 47 tag such as "en" or "zh-Hant".
	Tag string

	// Confidence is between 0 and 1.
	Confidence float64
}

// EntityKind is the kind of a named entity.
type EntityKind int

// The kinds of named entity.
const (
	EntityPerson EntityKind = iota
	EntityPlace
	EntityOrganization
)

func (k EntityKind) String() string {
	switch k {
	case EntityPerson:
		return "person"
	case EntityPlace:
		return "place"
	case EntityOrganization:
		return "organization"
	}
	return fmt.Sprintf("EntityKind(%d)", int(k))
}

// Entity is the name of a person, place or organization in a text.
type Entity struct {
	Text string
	Kind EntityKind

	// Start and End are byte offsets, so Text is text[Start:End].
	Start, End int
}

// Unit is a unit of text for [Client.Tokenize].
type Unit int

// The units of text.
const (
	UnitWord Unit = iota
	UnitSentence
	UnitParagraph
)

func (u Unit) String() string {
	switch u {
	case UnitWord:
		return "word"
	case UnitSentence:
		return "sentence"
	case UnitParagraph:
		return "paragraph"
	}
	return fmt.Sprintf("Unit(%d)", int(u))
}

// Token is a word, sentence or paragraph in a text, without surrounding
// whitespace.
type Token struct {
	Text string

	// Start and End are byte offsets, so Text is text[Start:End].
	Start, End int
}

// The offsets in Entity and Token would not match text if JSON encoding
// replaced invalid bytes.
var errInvalidUTF8 = fmt.Errorf("%w: text is not valid UTF-8", macml.ErrInvalidInput)

type span struct {
	Text  string `json:"text"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Kind  string `json:"kind"`
}

type spansResult struct {
	Spans []span `json:"spans"`
}

// DetectLanguage returns the most likely language of text. It returns an
// error matching [macml.ErrInvalidInput] if the language can't be detected,
// as with text that is only digits.
func (c *Client) DetectLanguage(ctx context.Context, text string) (Language, error) {
	langs, err := c.LanguageHypotheses(ctx, text, 1)
	if err != nil {
		return Language{}, err
	}
	if len(langs) == 0 {
		return Language{}, fmt.Errorf("%w: cannot detect the language of the text", macml.ErrInvalidInput)
	}
	return langs[0], nil
}

// LanguageHypotheses returns up to n languages that text might be in, most
// likely first. It returns no languages if none can be detected.
func (c *Client) LanguageHypotheses(ctx context.Context, text string, n int) ([]Language, error) {
	if n < 1 {
		return nil, fmt.Errorf("%w: n is %d, want at least 1", macml.ErrInvalidInput, n)
	}
	params := struct {
		Text string `json:"text"`
		Max  int    `json:"max"`
	}{text, n}
	var res struct {
		Languages []struct {
			Language   string  `json:"language"`
			Confidence float64 `json:"confidence"`
		} `json:"languages"`
	}
	if err := c.helper.Call(ctx, "nl.detectLanguages", params, &res); err != nil {
		return nil, err
	}
	langs := make([]Language, len(res.Languages))
	for i, l := range res.Languages {
		langs[i] = Language{Tag: l.Language, Confidence: l.Confidence}
	}
	return langs, nil
}

// Entities finds the names of people, places and organizations in text.
// language is a BCP 47 tag; if it is empty, the language is detected.
//
// Entities works in English, French, German, Italian, Portuguese, Russian,
// Spanish and Turkish, and returns an error matching [macml.ErrUnavailable]
// for other languages. The first call for a language may download its model,
// which can take a minute.
//
// text must be valid UTF-8.
func (c *Client) Entities(ctx context.Context, text, language string) ([]Entity, error) {
	if !utf8.ValidString(text) {
		return nil, errInvalidUTF8
	}
	if text == "" {
		return nil, nil
	}
	params := struct {
		Text     string `json:"text"`
		Language string `json:"language,omitempty"`
	}{text, language}
	var res spansResult
	if err := c.helper.Call(ctx, "nl.entities", params, &res); err != nil {
		return nil, err
	}
	var out []Entity
	for _, s := range res.Spans {
		var k EntityKind
		switch s.Kind {
		case "person":
			k = EntityPerson
		case "place":
			k = EntityPlace
		case "organization":
			k = EntityOrganization
		default:
			return nil, fmt.Errorf("%w: unknown entity kind %q", macml.ErrHelper, s.Kind)
		}
		out = append(out, Entity{Text: s.Text, Kind: k, Start: s.Start, End: s.End})
	}
	return out, nil
}

// Tokenize splits text into words, sentences or paragraphs. Words leave out
// punctuation. text must be valid UTF-8.
func (c *Client) Tokenize(ctx context.Context, text string, unit Unit) ([]Token, error) {
	if unit != UnitWord && unit != UnitSentence && unit != UnitParagraph {
		return nil, fmt.Errorf("%w: unknown unit %v", macml.ErrInvalidInput, unit)
	}
	if !utf8.ValidString(text) {
		return nil, errInvalidUTF8
	}
	if text == "" {
		return nil, nil
	}
	params := struct {
		Text string `json:"text"`
		Unit string `json:"unit"`
	}{text, unit.String()}
	var res spansResult
	if err := c.helper.Call(ctx, "nl.tokenize", params, &res); err != nil {
		return nil, err
	}
	out := make([]Token, len(res.Spans))
	for i, s := range res.Spans {
		out[i] = Token{Text: s.Text, Start: s.Start, End: s.End}
	}
	return out, nil
}
