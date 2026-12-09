package speech_test

import (
	"context"
	"fmt"
	"log"

	"github.com/pottekkat/macml/speech"
)

func Example() {
	ctx := context.Background()
	c, err := speech.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	t, err := c.Transcribe(ctx, "testdata/en.m4a", "en-US")
	if err != nil {
		log.Print(err)
		return
	}
	for _, s := range t.Segments {
		fmt.Printf("%5.1fs  %s\n", s.Start.Seconds(), s.Text)
	}
}

func ExampleClient_Install() {
	ctx := context.Background()
	c, err := speech.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	s, err := c.Status(ctx, "fr-FR")
	if err != nil {
		log.Print(err)
		return
	}
	if s == speech.StatusSupported {
		if err := c.Install(ctx, "fr-FR"); err != nil {
			log.Print(err)
			return
		}
	}
}
