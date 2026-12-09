// Package speech transcribes audio files on the device with Apple's Speech
// framework.
//
// Each locale needs a speech model. Use [Client.Status] to check whether one
// is installed and [Client.Install] to download it.
package speech

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"time"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/internal/helper"
)

// Client transcribes speech. It is safe for concurrent use. Call Close to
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

// Transcript is the text of an audio file.
type Transcript struct {
	Text string

	// Locale is the locale that transcribed the audio, as a BCP 47 tag.
	Locale string

	Segments []Segment
}

// Segment is a stretch of speech, usually a sentence.
type Segment struct {
	Text       string
	Start, End time.Duration
	Words      []Word
}

// Word is a word and where it is in the audio.
type Word struct {
	Text       string
	Start, End time.Duration

	// Confidence is between 0 and 1.
	Confidence float64
}

// Status is the availability of a locale's speech model.
type Status int

const (
	// StatusUnsupported means the locale cannot be transcribed.
	StatusUnsupported Status = iota
	// StatusSupported means the locale can be transcribed once its model is
	// installed.
	StatusSupported
	// StatusDownloading means the model is being downloaded.
	StatusDownloading
	// StatusInstalled means the locale is ready to transcribe.
	StatusInstalled
)

func (s Status) String() string {
	switch s {
	case StatusUnsupported:
		return "unsupported"
	case StatusSupported:
		return "supported"
	case StatusDownloading:
		return "downloading"
	case StatusInstalled:
		return "installed"
	}
	return fmt.Sprintf("Status(%d)", int(s))
}

type transcribeResult struct {
	Text     string `json:"text"`
	Locale   string `json:"locale"`
	Segments []struct {
		Text  string  `json:"text"`
		Start float64 `json:"start"`
		End   float64 `json:"end"`
		Words []struct {
			Text       string  `json:"text"`
			Start      float64 `json:"start"`
			End        float64 `json:"end"`
			Confidence float64 `json:"confidence"`
		} `json:"words"`
	} `json:"segments"`
}

type localeParams struct {
	Locale string `json:"locale,omitempty"`
}

// Transcribe transcribes the audio file at path. It reads any format that
// Core Audio does, such as WAV, AIFF, M4A and MP3.
//
// locale is a BCP 47 tag such as "en-US" or "fr". A tag without a region
// picks the closest supported locale, and an empty locale uses the system's.
// It returns an error matching [macml.ErrUnavailable] if the locale's model
// is not installed.
func (c *Client) Transcribe(ctx context.Context, path, locale string) (*Transcript, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty path", macml.ErrInvalidInput)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", macml.ErrInvalidInput, err)
	}
	params := struct {
		Path   string `json:"path"`
		Locale string `json:"locale,omitempty"`
	}{abs, locale}
	var res transcribeResult
	if err := c.helper.Call(ctx, "speech.transcribe", params, &res); err != nil {
		return nil, err
	}
	t := &Transcript{Text: res.Text, Locale: res.Locale}
	for _, s := range res.Segments {
		seg := Segment{Text: s.Text, Start: seconds(s.Start), End: seconds(s.End)}
		for _, w := range s.Words {
			seg.Words = append(seg.Words, Word{
				Text:       w.Text,
				Start:      seconds(w.Start),
				End:        seconds(w.End),
				Confidence: w.Confidence,
			})
		}
		t.Segments = append(t.Segments, seg)
	}
	return t, nil
}

// Status reports whether locale can be transcribed. An empty locale means
// the system's.
func (c *Client) Status(ctx context.Context, locale string) (Status, error) {
	var res struct {
		Status string `json:"status"`
	}
	if err := c.helper.Call(ctx, "speech.status", localeParams{locale}, &res); err != nil {
		return StatusUnsupported, err
	}
	switch res.Status {
	case "installed":
		return StatusInstalled, nil
	case "downloading":
		return StatusDownloading, nil
	case "supported":
		return StatusSupported, nil
	case "unsupported":
		return StatusUnsupported, nil
	}
	return StatusUnsupported, fmt.Errorf("%w: unknown status %q", macml.ErrHelper, res.Status)
}

// Install downloads and installs the speech model for locale, if it is not
// installed already. An empty locale means the system's. The download can
// take a minute or more. Cancelling ctx returns at once, but a download that
// has started may still finish.
func (c *Client) Install(ctx context.Context, locale string) error {
	return c.helper.Call(ctx, "speech.install", localeParams{locale}, nil)
}

// Locales returns the locales that transcription supports, as BCP 47 tags.
func (c *Client) Locales(ctx context.Context) ([]string, error) {
	var res struct {
		Locales []string `json:"locales"`
	}
	if err := c.helper.Call(ctx, "speech.locales", struct{}{}, &res); err != nil {
		return nil, err
	}
	return res.Locales, nil
}

func seconds(s float64) time.Duration {
	return time.Duration(math.Round(s * float64(time.Second)))
}
