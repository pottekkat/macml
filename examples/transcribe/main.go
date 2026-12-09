// Transcribe prints the speech in an audio file with timestamps, and can
// translate it.
//
// Usage:
//
//	transcribe [flags] audio
//
// The flags are:
//
//	-locale tag
//		the BCP 47 tag of the spoken language, such as "en-US"; the
//		system language if empty
//	-to tag
//		translate the transcript into this language, such as "es"
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/speech"
	"github.com/pottekkat/macml/translate"
)

func main() {
	locale := flag.String("locale", "", "the spoken language's `tag`")
	to := flag.String("to", "", "translate into the language with this `tag`")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: transcribe [flags] audio")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, flag.Arg(0), *locale, *to)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "transcribe:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, path, locale, to string) error {
	sc, err := speech.NewClient(ctx, nil)
	if err != nil {
		return err
	}
	defer sc.Close()

	t, err := sc.Transcribe(ctx, path, locale)
	if errors.Is(err, macml.ErrUnavailable) {
		name := locale
		if name == "" {
			name = "the system language"
		}
		fmt.Fprintf(os.Stderr, "transcribe: installing the speech model for %s\n", name)
		if err := sc.Install(ctx, locale); err != nil {
			return err
		}
		t, err = sc.Transcribe(ctx, path, locale)
	}
	if err != nil {
		return err
	}

	texts := make([]string, len(t.Segments))
	for i, s := range t.Segments {
		texts[i] = s.Text
	}
	if to != "" && len(texts) > 0 {
		tc, err := translate.NewClient(ctx, nil)
		if err != nil {
			return err
		}
		defer tc.Close()
		results, err := tc.TranslateAll(ctx, texts, t.Locale, to, nil)
		if err != nil {
			return err
		}
		for i, r := range results {
			texts[i] = r.Text
		}
	}

	for i, s := range t.Segments {
		fmt.Printf("[%s - %s] %s\n", timestamp(s.Start), timestamp(s.End), texts[i])
	}
	return nil
}

func timestamp(d time.Duration) string {
	d = d.Round(100 * time.Millisecond)
	m := d / time.Minute
	s := float64(d%time.Minute) / float64(time.Second)
	return fmt.Sprintf("%d:%04.1f", m, s)
}
