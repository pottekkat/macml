// Package vision recognizes text in images with Apple's Vision framework.
//
// Recognition runs on the device. The first accurate-level request after
// installing a new macml version can take 15 to 40 seconds while macOS
// compiles the model for the Neural Engine; later requests take a fraction
// of a second.
package vision

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"slices"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/internal/helper"
)

// Client runs Vision requests. It is safe for concurrent use. Call Close to
// stop its helper process.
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

// Level trades recognition speed for accuracy.
type Level int

const (
	// LevelAccurate uses a neural network that handles more fonts, layouts
	// and languages.
	LevelAccurate Level = iota
	// LevelFast uses character detection, which is faster but less accurate.
	LevelFast
)

func (l Level) String() string {
	switch l {
	case LevelAccurate:
		return "accurate"
	case LevelFast:
		return "fast"
	}
	return fmt.Sprintf("Level(%d)", int(l))
}

// TextOptions configures text recognition. A nil *TextOptions uses the
// defaults.
type TextOptions struct {
	// Languages lists the languages to recognize as BCP 47 tags, such as
	// "en-US" or "zh-Hant", in order of priority. If empty, Vision detects
	// the language. See [Client.TextLanguages] for the supported languages.
	Languages []string

	Level Level

	// DisableLanguageCorrection turns off the language model that fixes
	// recognized words. Set it for codes, serial numbers and other text
	// that is not words.
	DisableLanguageCorrection bool

	// CustomWords are words that language correction should prefer, such
	// as product names.
	CustomWords []string

	// MinTextHeight is the height of the smallest text to recognize, as a
	// fraction of the image height. Zero uses Vision's default of 1/32.
	// Smaller values find smaller text but are slower.
	MinTextHeight float64
}

// TextResult is the text found in an image.
type TextResult struct {
	// Size is the size of the image in pixels, after applying its EXIF
	// orientation.
	Size image.Point

	// Lines holds the lines of text in the order Vision returns them,
	// which is usually reading order.
	Lines []TextLine
}

// TextLine is a line of recognized text.
type TextLine struct {
	Text string

	// Confidence is between 0 and 1. Fast recognition reports only coarse
	// values, such as 0.5.
	Confidence float64

	// Bounds is the line's bounding box in pixels, with the origin at the
	// top left of the upright image.
	Bounds image.Rectangle
}

type imageSource struct {
	Path string `json:"path,omitempty"`
	Data []byte `json:"data,omitempty"`
}

type recognizeTextParams struct {
	Image              imageSource `json:"image"`
	Languages          []string    `json:"languages,omitempty"`
	Level              string      `json:"level"`
	LanguageCorrection bool        `json:"languageCorrection"`
	CustomWords        []string    `json:"customWords,omitempty"`
	MinTextHeight      float64     `json:"minTextHeight,omitempty"`
}

type recognizeTextResult struct {
	Width  int `json:"width"`
	Height int `json:"height"`
	Lines  []struct {
		Text       string  `json:"text"`
		Confidence float64 `json:"confidence"`
		X          int     `json:"x"`
		Y          int     `json:"y"`
		Width      int     `json:"width"`
		Height     int     `json:"height"`
	} `json:"lines"`
}

// RecognizeText finds text in the image file at path. It reads the image
// formats that macOS can decode, such as PNG, JPEG, HEIC, TIFF and WebP, but
// not PDF.
func (c *Client) RecognizeText(ctx context.Context, path string, opts *TextOptions) (*TextResult, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", macml.ErrInvalidInput)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", macml.ErrInvalidInput, err)
	}
	return c.recognizeText(ctx, imageSource{Path: abs}, opts)
}

// RecognizeTextBytes is like [Client.RecognizeText] but takes the contents
// of an image file.
func (c *Client) RecognizeTextBytes(ctx context.Context, data []byte, opts *TextOptions) (*TextResult, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty image", macml.ErrInvalidInput)
	}
	return c.recognizeText(ctx, imageSource{Data: data}, opts)
}

func (c *Client) recognizeText(ctx context.Context, src imageSource, opts *TextOptions) (*TextResult, error) {
	var o TextOptions
	if opts != nil {
		o = *opts
	}
	if o.Level != LevelAccurate && o.Level != LevelFast {
		return nil, fmt.Errorf("%w: unknown level %v", macml.ErrInvalidInput, o.Level)
	}
	if !(o.MinTextHeight >= 0 && o.MinTextHeight <= 1) {
		return nil, fmt.Errorf("%w: MinTextHeight %v is not between 0 and 1", macml.ErrInvalidInput, o.MinTextHeight)
	}
	params := recognizeTextParams{
		Image:              src,
		Languages:          o.Languages,
		Level:              o.Level.String(),
		LanguageCorrection: !o.DisableLanguageCorrection,
		CustomWords:        o.CustomWords,
		MinTextHeight:      o.MinTextHeight,
	}
	var res recognizeTextResult
	if err := c.helper.Call(ctx, "vision.recognizeText", params, &res); err != nil {
		return nil, err
	}
	out := &TextResult{
		Size:  image.Pt(res.Width, res.Height),
		Lines: make([]TextLine, len(res.Lines)),
	}
	for i, l := range res.Lines {
		out.Lines[i] = TextLine{
			Text:       l.Text,
			Confidence: l.Confidence,
			Bounds:     image.Rect(l.X, l.Y, l.X+l.Width, l.Y+l.Height),
		}
	}
	return out, nil
}

// TextLanguages returns the languages that text recognition supports at the
// given level, as sorted BCP 47 tags.
func (c *Client) TextLanguages(ctx context.Context, level Level) ([]string, error) {
	if level != LevelAccurate && level != LevelFast {
		return nil, fmt.Errorf("%w: unknown level %v", macml.ErrInvalidInput, level)
	}
	params := struct {
		Level string `json:"level"`
	}{level.String()}
	var res struct {
		Languages []string `json:"languages"`
	}
	if err := c.helper.Call(ctx, "vision.textLanguages", params, &res); err != nil {
		return nil, err
	}
	slices.Sort(res.Languages)
	return res.Languages, nil
}
