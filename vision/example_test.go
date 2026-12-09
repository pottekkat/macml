package vision_test

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/vision"
)

func Example() {
	ctx := context.Background()
	c, err := vision.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	res, err := c.RecognizeText(ctx, "receipt.jpg", nil)
	if err != nil {
		log.Print(err)
		return
	}
	for _, line := range res.Lines {
		fmt.Println(line.Text)
	}
}

func ExampleClient_RecognizeText_options() {
	ctx := context.Background()
	c, err := vision.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	res, err := c.RecognizeText(ctx, "label.png", &vision.TextOptions{
		Languages:                 []string{"de-DE", "en-US"},
		DisableLanguageCorrection: true,
	})
	if errors.Is(err, macml.ErrInvalidInput) {
		log.Printf("cannot read label.png: %v", err)
		return
	}
	if err != nil {
		log.Print(err)
		return
	}
	for _, line := range res.Lines {
		fmt.Printf("%v %.2f %s\n", line.Bounds, line.Confidence, line.Text)
	}
}
