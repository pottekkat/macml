// Ocr prints the text in images.
//
// Usage:
//
//	ocr [flags] image...
//
// The flags are:
//
//	-lang tags
//		comma-separated BCP 47 tags of the languages to recognize, in order
//		of priority, such as "en-US,fr-FR"; detected if empty
//	-fast
//		use fast recognition, which is less accurate
//	-boxes
//		print each line's bounding box and confidence before its text
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/pottekkat/macml/vision"
)

func main() {
	lang := flag.String("lang", "", "comma-separated `tags` of the languages to recognize")
	fast := flag.Bool("fast", false, "use fast recognition")
	boxes := flag.Bool("boxes", false, "print bounding boxes and confidence")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: ocr [flags] image...")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	opts := &vision.TextOptions{}
	if *lang != "" {
		for l := range strings.SplitSeq(*lang, ",") {
			opts.Languages = append(opts.Languages, strings.TrimSpace(l))
		}
	}
	if *fast {
		opts.Level = vision.LevelFast
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, flag.Args(), opts, *boxes)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ocr:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, paths []string, opts *vision.TextOptions, boxes bool) error {
	c, err := vision.NewClient(ctx, nil)
	if err != nil {
		return err
	}
	defer c.Close()

	var errs []error
	printed := false
	for _, path := range paths {
		res, err := c.RecognizeText(ctx, path, opts)
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			errs = append(errs, err)
			continue
		}
		if len(paths) > 1 {
			if printed {
				fmt.Println()
			}
			fmt.Printf("==> %s <==\n", path)
			printed = true
		}
		for _, line := range res.Lines {
			if boxes {
				fmt.Printf("%v %.2f ", line.Bounds, line.Confidence)
			}
			fmt.Println(line.Text)
		}
	}
	return errors.Join(errs...)
}
