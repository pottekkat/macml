package nl_test

import (
	"context"
	"fmt"
	"log"

	"github.com/pottekkat/macml/nl"
)

func Example() {
	ctx := context.Background()
	c, err := nl.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	lang, err := c.DetectLanguage(ctx, "Esto está en español")
	if err != nil {
		log.Print(err)
		return
	}
	fmt.Println(lang.Tag)
}

func ExampleClient_Entities() {
	ctx := context.Background()
	c, err := nl.NewClient(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer c.Close()

	entities, err := c.Entities(ctx, "Anu met Rahul at the Infosys office in Bengaluru.", "en")
	if err != nil {
		log.Print(err)
		return
	}
	for _, e := range entities {
		fmt.Println(e.Kind, e.Text)
	}
}
