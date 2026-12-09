// Package translate translates text offline with Apple's Translation
// framework.
//
// Translation runs on the device, but only between languages that are
// downloaded. Download them in System Settings > General > Language & Region
// > Translation Languages. Use [Client.Status] to check a language pair.
package translate

import (
	"context"
	"fmt"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/internal/helper"
)

// Client translates text. It is safe for concurrent use. Call Close to stop
// its helper process.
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

// Strategy chooses between translation quality and speed.
type Strategy int

const (
	// StrategyHighFidelity favors quality and supports the most languages.
	StrategyHighFidelity Strategy = iota
	// StrategyLowLatency favors speed. It supports fewer languages, which
	// are downloaded separately, and needs macOS 26.4 or later.
	StrategyLowLatency
)

func (s Strategy) String() string {
	switch s {
	case StrategyHighFidelity:
		return "highFidelity"
	case StrategyLowLatency:
		return "lowLatency"
	}
	return fmt.Sprintf("Strategy(%d)", int(s))
}

// Options configures translation. A nil *Options uses the defaults.
type Options struct {
	Strategy Strategy
}

// Result is a translated text.
type Result struct {
	Text string

	// Source and Target are the languages translated from and to, as BCP 47
	// tags.
	Source string
	Target string
}

// Status is the availability of a language pair.
type Status int

const (
	// StatusUnsupported means the pair cannot be translated.
	StatusUnsupported Status = iota
	// StatusSupported means the pair can be translated once its languages
	// are downloaded.
	StatusSupported
	// StatusInstalled means the pair is ready to translate.
	StatusInstalled
)

func (s Status) String() string {
	switch s {
	case StatusUnsupported:
		return "unsupported"
	case StatusSupported:
		return "supported"
	case StatusInstalled:
		return "installed"
	}
	return fmt.Sprintf("Status(%d)", int(s))
}

type translateParams struct {
	Texts    []string `json:"texts"`
	Source   string   `json:"source,omitempty"`
	Target   string   `json:"target"`
	Strategy string   `json:"strategy"`
}

type translateResult struct {
	Translations []struct {
		Text   string `json:"text"`
		Source string `json:"source"`
		Target string `json:"target"`
	} `json:"translations"`
}

// Translate translates text from source to target, given as BCP 47 tags such
// as "en", "fr-CA" or "zh-Hant". If source is empty, the language of the text
// is detected, and text that is already in the target language is returned
// unchanged.
//
// It returns an error matching [macml.ErrUnavailable] if the languages are
// not downloaded.
func (c *Client) Translate(ctx context.Context, text, source, target string, opts *Options) (*Result, error) {
	res, err := c.TranslateAll(ctx, []string{text}, source, target, opts)
	if err != nil {
		return nil, err
	}
	return &res[0], nil
}

// TranslateAll is like [Client.Translate] but translates several texts in
// one request, which is faster than translating them one at a time. The
// results are in the same order as texts. If source is empty, the language
// of each text is detected separately.
func (c *Client) TranslateAll(ctx context.Context, texts []string, source, target string, opts *Options) ([]Result, error) {
	o, err := options(opts)
	if err != nil {
		return nil, err
	}
	if target == "" {
		return nil, fmt.Errorf("%w: empty target language", macml.ErrInvalidInput)
	}
	if len(texts) == 0 {
		return nil, nil
	}
	for i, t := range texts {
		if t == "" {
			return nil, fmt.Errorf("%w: text %d is empty", macml.ErrInvalidInput, i)
		}
	}
	params := translateParams{
		Texts:    texts,
		Source:   source,
		Target:   target,
		Strategy: o.Strategy.String(),
	}
	var res translateResult
	if err := c.helper.Call(ctx, "translate.translate", params, &res); err != nil {
		return nil, err
	}
	if len(res.Translations) != len(texts) {
		return nil, fmt.Errorf("%w: got %d translations for %d texts", macml.ErrHelper, len(res.Translations), len(texts))
	}
	out := make([]Result, len(res.Translations))
	for i, t := range res.Translations {
		out[i] = Result{Text: t.Text, Source: t.Source, Target: t.Target}
	}
	return out, nil
}

// Status reports whether text can be translated from source to target.
func (c *Client) Status(ctx context.Context, source, target string, opts *Options) (Status, error) {
	o, err := options(opts)
	if err != nil {
		return StatusUnsupported, err
	}
	if source == "" || target == "" {
		return StatusUnsupported, fmt.Errorf("%w: empty language", macml.ErrInvalidInput)
	}
	params := struct {
		Source   string `json:"source"`
		Target   string `json:"target"`
		Strategy string `json:"strategy"`
	}{source, target, o.Strategy.String()}
	var res struct {
		Status string `json:"status"`
	}
	if err := c.helper.Call(ctx, "translate.status", params, &res); err != nil {
		return StatusUnsupported, err
	}
	switch res.Status {
	case "installed":
		return StatusInstalled, nil
	case "supported":
		return StatusSupported, nil
	case "unsupported":
		return StatusUnsupported, nil
	}
	return StatusUnsupported, fmt.Errorf("%w: unknown status %q", macml.ErrHelper, res.Status)
}

// Languages returns the languages that translation supports, as BCP 47
// tags. Not every pair of them can be translated; see [Client.Status].
func (c *Client) Languages(ctx context.Context, opts *Options) ([]string, error) {
	o, err := options(opts)
	if err != nil {
		return nil, err
	}
	params := struct {
		Strategy string `json:"strategy"`
	}{o.Strategy.String()}
	var res struct {
		Languages []string `json:"languages"`
	}
	if err := c.helper.Call(ctx, "translate.languages", params, &res); err != nil {
		return nil, err
	}
	return res.Languages, nil
}

func options(opts *Options) (Options, error) {
	var o Options
	if opts != nil {
		o = *opts
	}
	if o.Strategy != StrategyHighFidelity && o.Strategy != StrategyLowLatency {
		return o, fmt.Errorf("%w: unknown strategy %v", macml.ErrInvalidInput, o.Strategy)
	}
	return o, nil
}
