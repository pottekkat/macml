package fm_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/pottekkat/macml/fm"
)

func Example() {
	ctx := context.Background()
	s, err := fm.Start(ctx, nil)
	if err != nil {
		log.Print(err)
		return
	}
	defer s.Close()

	body := `{"model":"system","messages":[{"role":"user","content":"Name three French cheeses."}]}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL()+"/chat/completions", strings.NewReader(body))
	if err != nil {
		log.Print(err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.HTTPClient().Do(req)
	if err != nil {
		log.Print(err)
		return
	}
	defer res.Body.Close()

	var completion struct {
		Choices []struct {
			Message struct{ Content string }
		}
		Error struct{ Message string }
	}
	if err := json.NewDecoder(res.Body).Decode(&completion); err != nil {
		log.Print(err)
		return
	}
	if res.StatusCode != http.StatusOK || len(completion.Choices) == 0 {
		log.Print(res.Status, ": ", completion.Error.Message)
		return
	}
	fmt.Println(completion.Choices[0].Message.Content)
}
