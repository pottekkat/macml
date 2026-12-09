package translate_test

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/pottekkat/macml"
	"github.com/pottekkat/macml/translate"
)

func Example() {
	ctx := context.Background()
	c, err := translate.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	res, err := c.Translate(ctx, "Where is the station?", "en", "es", nil)
	if errors.Is(err, macml.ErrUnavailable) {
		log.Print("download English and Spanish in System Settings first")
		return
	}
	if err != nil {
		log.Print(err)
		return
	}
	fmt.Println(res.Text)
}

func ExampleClient_TranslateAll() {
	ctx := context.Background()
	c, err := translate.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	texts := []string{"Bonjour", "Guten Tag", "Buongiorno"}
	res, err := c.TranslateAll(ctx, texts, "", "en", nil)
	if err != nil {
		log.Print(err)
		return
	}
	for i, r := range res {
		fmt.Printf("%s (%s): %s\n", texts[i], r.Source, r.Text)
	}
}

func ExampleClient_Status() {
	ctx := context.Background()
	c, err := translate.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	status, err := c.Status(ctx, "en", "ja", nil)
	if err != nil {
		log.Print(err)
		return
	}
	switch status {
	case translate.StatusInstalled:
		fmt.Println("ready")
	case translate.StatusSupported:
		fmt.Println("download English and Japanese in System Settings")
	case translate.StatusUnsupported:
		fmt.Println("this pair cannot be translated")
	}
}
