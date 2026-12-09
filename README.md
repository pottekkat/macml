# macml

[![Go Reference](https://pkg.go.dev/badge/github.com/pottekkat/macml.svg)](https://pkg.go.dev/github.com/pottekkat/macml)
[![CI](https://github.com/pottekkat/macml/actions/workflows/ci.yml/badge.svg)](https://github.com/pottekkat/macml/actions/workflows/ci.yml)

macml lets you use the machine learning frameworks built into macOS from Go: Vision, Translation, Speech, NaturalLanguage and Foundation Models. Everything runs on your Mac.

For example, to print the text in an image:

```go
c, err := vision.NewClient(ctx, nil)
if err != nil {
	return err
}
defer c.Close()

res, err := c.RecognizeText(ctx, "receipt.jpg", nil)
if err != nil {
	return err
}
for _, line := range res.Lines {
	fmt.Println(line.Bounds, line.Text)
}
```

> [!NOTE]
> macml is new and its API may change before v1.0.0.

## Installation

Prerequisites:

- macOS 26 or later on Apple silicon
- Go 1.26 or later
- For the `fm` package, macOS 27 with Apple Intelligence turned on, and the Foundation Models terms accepted with `sudo fm license`

To add macml to your module, run:

```sh
go get github.com/pottekkat/macml
```

macml doesn't use cgo. The Swift helper it runs comes prebuilt inside the module, so you only need Go to build your program.

> [!TIP]
> The packages also compile on other platforms, where `NewClient` and `fm.Start` return `macml.ErrUnsupportedPlatform`. You can check for it and fall back.

## Usage

macml has one package for each framework:

| Package | Framework | What it does |
| --- | --- | --- |
| [`vision`](https://pkg.go.dev/github.com/pottekkat/macml/vision) | Vision | Text recognition (OCR) |
| [`translate`](https://pkg.go.dev/github.com/pottekkat/macml/translate) | Translation | Offline translation |
| [`speech`](https://pkg.go.dev/github.com/pottekkat/macml/speech) | Speech | Transcription with word timings |
| [`nl`](https://pkg.go.dev/github.com/pottekkat/macml/nl) | NaturalLanguage | Language detection, named entities, tokenization |
| [`fm`](https://pkg.go.dev/github.com/pottekkat/macml/fm) | Foundation Models | The on-device language model, through an OpenAI-compatible API |

The [package documentation](https://pkg.go.dev/github.com/pottekkat/macml) covers the options and errors. The examples below show the basics.

### translate

To translate text from one language to another:

```go
c, err := translate.NewClient(ctx, nil)
if err != nil {
	return err
}
defer c.Close()

res, err := c.Translate(ctx, "Where is the station?", "en", "es", nil)
if err != nil {
	return err
}
fmt.Println(res.Text) // ¿Dónde está la estación?
```

> [!NOTE]
> You can only translate between languages downloaded in System Settings > General > Language & Region > Translation Languages.

### speech

To transcribe an audio file:

```go
c, err := speech.NewClient(ctx, nil)
if err != nil {
	return err
}
defer c.Close()

t, err := c.Transcribe(ctx, "meeting.m4a", "en-US")
if err != nil {
	return err
}
fmt.Println(t.Text)
```

Each locale needs a speech model. If it isn't on your Mac, `Client.Install` downloads it.

### nl

To detect the language of a text and find the names in it:

```go
c, err := nl.NewClient(ctx, nil)
if err != nil {
	return err
}
defer c.Close()

lang, err := c.DetectLanguage(ctx, "Esto está en español")
if err != nil {
	return err
}
fmt.Println(lang.Tag) // es

entities, err := c.Entities(ctx, "Maria met John at the Google office in London.", "en")
if err != nil {
	return err
}
for _, e := range entities {
	fmt.Println(e.Kind, e.Text)
}
// person Maria
// person John
// organization Google
// place London
```

### fm

macOS 27 comes with `fm serve`, an OpenAI-compatible server for Apple's on-device language model. The `fm` package starts it on a private Unix socket, and you talk to it with an OpenAI client library.

The example below uses [openai-go](https://github.com/openai/openai-go):

```go
s, err := fm.Start(ctx, nil)
if err != nil {
	return err
}
defer s.Close()

client := openai.NewClient(
	option.WithBaseURL(s.BaseURL()),
	option.WithHTTPClient(s.HTTPClient()),
)
res, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
	Model:    "system",
	Messages: []openai.ChatCompletionMessageParamUnion{openai.UserMessage("Name three French cheeses.")},
})
if err != nil {
	return err
}
fmt.Println(res.Choices[0].Message.Content)
```

## Examples

The [`examples/`](examples) folder has small commands you can run without cloning the repository.

`ocr` prints the text in images. To try it on a sample image, run:

```sh
curl -LO https://raw.githubusercontent.com/pottekkat/macml/main/vision/testdata/hello.png
go run github.com/pottekkat/macml/examples/ocr@latest hello.png
```

Output:

```text
Hello from macml
The quick brown fox
```

`transcribe` prints the speech in an audio file, and with `-to` translates it. To transcribe a French sample and translate it into English, run:

```sh
curl -LO https://raw.githubusercontent.com/pottekkat/macml/main/speech/testdata/fr.m4a
go run github.com/pottekkat/macml/examples/transcribe@latest -locale fr-FR -to en fr.m4a
```

Output:

```text
[0:00.2 - 0:03.4] Hello, I would like a coffee please
```

`entities` prints the language of a text and the names in it:

```sh
go run github.com/pottekkat/macml/examples/entities@latest "Maria met John at the Google office in London."
```

Output:

```text
language: en (0.72)
person       Maria
person       John
organization Google
place        London
```

`ask` sends a prompt to the on-device model:

```sh
go run github.com/pottekkat/macml/examples/ask@latest "What is the capital of Japan?"
```

Output:

```text
Tokyo
```

## Development

The Swift sources for the helper are in [`swift/`](swift). The Makefile has the tasks you need:

```sh
make check          # check formatting, lint, test, vulncheck
make helper         # rebuild the helper
make verify-helper  # check the committed helper matches the sources
```

## Contributing

macml doesn't accept pull requests. If you find a bug or want a feature, please [open an issue](https://github.com/pottekkat/macml/issues).

## License

[MIT](LICENSE)
