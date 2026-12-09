// Entities prints the language of a text and the names of people, places
// and organizations in it.
//
// Usage:
//
//	entities [text...]
//
// With no arguments, entities reads the text from standard input.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/pottekkat/macml/nl"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: entities [text...]")
	}
	flag.Parse()

	text := strings.Join(flag.Args(), " ")
	if flag.NArg() == 0 {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "entities:", err)
			os.Exit(1)
		}
		text = string(b)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, text)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "entities:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, text string) error {
	c, err := nl.NewClient(ctx, nil)
	if err != nil {
		return err
	}
	defer c.Close()

	lang, err := c.DetectLanguage(ctx, text)
	if err != nil {
		return err
	}
	fmt.Printf("language: %s (%.2f)\n", lang.Tag, lang.Confidence)

	entities, err := c.Entities(ctx, text, lang.Tag)
	if err != nil {
		return err
	}
	for _, e := range entities {
		fmt.Printf("%-12s %s\n", e.Kind, e.Text)
	}
	return nil
}
