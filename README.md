# macml

[![Go Reference](https://pkg.go.dev/badge/github.com/pottekkat/macml.svg)](https://pkg.go.dev/github.com/pottekkat/macml)
[![CI](https://github.com/pottekkat/macml/actions/workflows/ci.yml/badge.svg)](https://github.com/pottekkat/macml/actions/workflows/ci.yml)

macml is a Go library for the machine learning frameworks built into macOS: Vision, Translation, Speech, NaturalLanguage and Foundation Models. Everything runs on the Mac.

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

## Install

```sh
go get github.com/pottekkat/macml
```

macml needs macOS 26 or later on Apple silicon and Go 1.26 or later. The `fm` package needs macOS 27 with Apple Intelligence turned on. On other platforms the packages compile and `NewClient` returns `macml.ErrUnsupportedPlatform`.

macml doesn't use cgo. The Swift helper it runs is prebuilt and embedded in the module, so building needs only Go.

## Packages

| Package | Framework | What it does |
| --- | --- | --- |
| [`vision`](https://pkg.go.dev/github.com/pottekkat/macml/vision) | Vision | Text recognition (OCR) |
| [`translate`](https://pkg.go.dev/github.com/pottekkat/macml/translate) | Translation | Offline translation |
| [`speech`](https://pkg.go.dev/github.com/pottekkat/macml/speech) | Speech | Transcription with word timings |
| [`nl`](https://pkg.go.dev/github.com/pottekkat/macml/nl) | NaturalLanguage | Language detection, named entities, tokenization |
| [`fm`](https://pkg.go.dev/github.com/pottekkat/macml/fm) | Foundation Models | The on-device language model, through any OpenAI client |

See the package documentation for options and details.

### translate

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

Translation works only between languages downloaded in System Settings > General > Language & Region > Translation Languages.

### speech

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

`Client.Install` downloads the model for a locale.

### nl

```go
c, err := nl.NewClient(ctx, nil)
if err != nil {
	return err
}
defer c.Close()

lang, err := c.DetectLanguage(ctx, "Esto está en español")
// {Tag: "es", Confidence: 0.99}

entities, err := c.Entities(ctx, "Maria met John at the Google office in London.", "en")
// person Maria, person John, organization Google, place London
```

### fm

`fm` starts `fm serve`, the OpenAI-compatible server that comes with macOS 27, on a private Unix socket. Use it with any OpenAI client, here [openai-go](https://github.com/openai/openai-go):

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
```

## Examples

[`examples/`](examples) has a command for each package.

`ocr` prints the text in images:

```console
$ go run github.com/pottekkat/macml/examples/ocr@latest hello.png
Hello from macml
The quick brown fox
```

`transcribe` prints the speech in an audio file, and with `-to` translates it:

```console
$ go run github.com/pottekkat/macml/examples/transcribe@latest -locale fr-FR -to en coffee.m4a
[0:00.2 - 0:03.4] Hello, I would like a coffee please
```

`entities` prints the language of a text and the names in it:

```console
$ go run github.com/pottekkat/macml/examples/entities@latest "Maria met John at the Google office in London."
language: en (0.72)
person       Maria
person       John
organization Google
place        London
```

`ask` sends a prompt to the on-device model:

```console
$ go run github.com/pottekkat/macml/examples/ask@latest "What is the capital of Japan?"
Tokyo
```

## Development

The helper's Swift sources are in [`swift/`](swift).

```sh
make check          # format, lint, test, vulncheck
make helper         # rebuild the helper
make verify-helper  # check the committed helper matches the sources
```

## License

[MIT](LICENSE)
