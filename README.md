# macml

[![Go Reference](https://pkg.go.dev/badge/github.com/pottekkat/macml.svg)](https://pkg.go.dev/github.com/pottekkat/macml)
[![CI](https://github.com/pottekkat/macml/actions/workflows/ci.yml/badge.svg)](https://github.com/pottekkat/macml/actions/workflows/ci.yml)

macml lets Go programs use the machine learning frameworks built into macOS. Everything runs on the Mac with no API keys or network connection.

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

## Requirements

- macOS 26 or later on Apple silicon
- Go 1.26 or later
- For the `fm` package, macOS 27 with Apple Intelligence turned on

macml compiles on any platform. Elsewhere, `NewClient` returns `macml.ErrUnsupportedPlatform`, so a cross-platform program can check for that and fall back.

## Install

```sh
go get github.com/pottekkat/macml
```

macml doesn't use cgo and its Swift helper comes prebuilt, so building needs only Go: no C compiler or Xcode. You can also cross-compile for the Mac from Linux or Windows.

## Packages

| Package | Framework | What it does |
| --- | --- | --- |
| [`vision`](https://pkg.go.dev/github.com/pottekkat/macml/vision) | Vision | Text recognition (OCR) with bounding boxes |
| [`translate`](https://pkg.go.dev/github.com/pottekkat/macml/translate) | Translation | Offline translation between about 25 languages |
| [`speech`](https://pkg.go.dev/github.com/pottekkat/macml/speech) | Speech | Transcription of audio files with word timings |
| [`nl`](https://pkg.go.dev/github.com/pottekkat/macml/nl) | NaturalLanguage | Language detection, named entities and tokenization |
| [`fm`](https://pkg.go.dev/github.com/pottekkat/macml/fm) | Foundation Models | Apple's on-device language model, for any OpenAI client library |

### vision

`RecognizeText` reads an image file; `RecognizeTextBytes` takes the image in memory. Either one accepts the formats macOS can decode, such as PNG, JPEG, HEIC, TIFF and WebP. PDF is not supported.

```go
res, err := c.RecognizeText(ctx, "label.png", &vision.TextOptions{
	Languages:                 []string{"de-DE", "en-US"},
	DisableLanguageCorrection: true,
})
```

`TextOptions` sets:

- `Languages`: BCP 47 tags in priority order. Leave it empty to let Vision detect the language. `TextLanguages` lists the supported languages.
- `Level`: `LevelAccurate` (the default) or `LevelFast`.
- `DisableLanguageCorrection`: set it for serial numbers, codes and other text that isn't words.
- `CustomWords`: words that language correction should prefer, such as product names.
- `MinTextHeight`: the smallest text to look for, as a fraction of the image height.

Each `TextLine` has the text, a confidence between 0 and 1, and a bounding box in pixels with the origin at the top left. Bounding boxes are in the upright image: a photo with an EXIF rotation gets boxes that match how it displays, and `TextResult.Size` is the upright size.

The first request at `LevelAccurate` after you install a new version of macml can take 15 to 40 seconds. macOS compiles the model for the Neural Engine on first use and caches the result, so later requests take a fraction of a second. To keep that delay out of a user's request, make one accurate request right after you install or deploy a new version.

### translate

`Translate` translates one text and `TranslateAll` translates several in one request. Languages are BCP 47 tags such as `en`, `fr-CA` or `zh-Hant`.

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

Pass an empty source language to detect it. `TranslateAll` detects the language of each text separately, so one call can translate a mix of languages, and text that is already in the target language comes back unchanged.

```go
res, err := c.TranslateAll(ctx, []string{"Bonjour", "Guten Tag"}, "", "en", nil)
// res[0]: {Text: "hello", Source: "fr", Target: "en"}
// res[1]: {Text: "good day", Source: "de", Target: "en"}
```

Translation works only between languages that are downloaded to the Mac, and macOS asks the user before it downloads them. A program without a window can't show that prompt, so download languages in System Settings > General > Language & Region > Translation Languages. Until then, translating returns `macml.ErrUnavailable`. `Status` tells you where a pair stands:

```go
status, err := c.Status(ctx, "en", "ja", nil)
// translate.StatusInstalled: ready to translate
// translate.StatusSupported: download the languages first
// translate.StatusUnsupported: this pair can't be translated
```

`Options.Strategy` trades quality for speed. `StrategyHighFidelity`, the default, gives the best translations and supports the most languages. `StrategyLowLatency` is faster but supports fewer languages, which are downloaded separately, and needs macOS 26.4. `Languages` lists the languages for either strategy.

### speech

`Transcribe` turns an audio file into text. It reads the formats Core Audio can, such as WAV, AIFF, M4A and MP3.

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
for _, s := range t.Segments {
	fmt.Printf("%v-%v %s\n", s.Start, s.End, s.Text)
}
```

The locale is a BCP 47 tag. A tag without a region, such as `fr`, picks the closest supported locale, and an empty string uses the system's. `Transcript.Locale` says which one was used. The transcript is split into segments, usually sentences, and each segment lists its words with start and end times and a confidence between 0 and 1. `Locales` lists the 45 or so supported locales.

Each locale needs a speech model on the Mac. Transcribing with a locale whose model isn't installed returns `macml.ErrUnavailable`. Unlike translation languages, models can be installed without asking the user:

```go
status, err := c.Status(ctx, "fr-FR")
if err != nil {
	return err
}
if status == speech.StatusSupported {
	err = c.Install(ctx, "fr-FR") // downloads the model
}
```

The French model took about 35 seconds to download in testing. Once a model is installed, transcription is much faster than real time: half a minute of speech took under a second on an M5 Pro.

### nl

`DetectLanguage` returns the most likely language of a text, and `LanguageHypotheses` returns several candidates with their confidence. Detection works even on a single word.

```go
c, err := nl.NewClient(ctx, nil)
if err != nil {
	return err
}
defer c.Close()

lang, err := c.DetectLanguage(ctx, "Esto está en español")
// lang: {Tag: "es", Confidence: 0.99}
```

`Entities` finds the names of people, places and organizations:

```go
entities, err := c.Entities(ctx, "Maria met John at the Google office in London.", "en")
// person Maria, person John, organization Google, place London
```

Pass an empty language to detect it. Entities work in English, French, German, Italian, Portuguese, Russian, Spanish and Turkish; other languages return `macml.ErrUnavailable`. macOS downloads the model for a language the first time it's used, which can take a minute.

`Tokenize` splits text into words, sentences or paragraphs, in any language. Each `Token`, like each `Entity`, has byte offsets into the text you passed, so `text[t.Start:t.End] == t.Text`.

### fm

macOS 27 comes with `fm serve`, a server that puts Apple's on-device language model behind an OpenAI-compatible API. The `fm` package doesn't wrap the model. It starts the server and gives you what an OpenAI client needs to reach it:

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

This example uses [openai-go](https://github.com/openai/openai-go); macml itself doesn't depend on it. `Start` takes about a third of a second.

Run on its own, `fm serve` listens on a TCP port with no password and allows requests from any website. `Start` runs it on a Unix socket in a directory only your user can open, and the client from `HTTPClient` connects to that socket. The server stops when you call `Close` or when your program exits.

That client also fixes a quirk: `fm serve` streams its answer unless the request sets `"stream": false`, and most OpenAI clients leave the field out. The client sets it to false in chat completion requests that don't set it, so `New` and `NewStreaming` in openai-go both work.

`Start` returns `macml.ErrUnavailable` on macOS 26, which has no `fm`, and when the on-device model can't run, for example with Apple Intelligence turned off. `Models` lists the server's models with the reason any of them is unavailable. Besides `system` there is `pcc`, Apple's larger model on Private Cloud Compute, which `fm serve` reports as unavailable outside the Terminal app.

The on-device model reads 8,192 tokens at once, its answer included. `fm serve` ignores `max_tokens` and `logprobs`, and rejects `stop`, `n` above 1 and the `json_object` response format; use `json_schema` for structured output. In testing, the model did well at classifying, tagging, extracting fields and rewriting text, and got arithmetic and facts wrong.

## Examples

[`examples/`](examples) has a small program for each package. `ocr` prints the text in images:

```console
$ go run github.com/pottekkat/macml/examples/ocr@latest -boxes hello.png
(41,55)-(398,92) 1.00 Hello from macml
(37,145)-(450,190) 1.00 The quick brown fox
```

`transcribe` prints the speech in an audio file with timestamps. With `-to` it translates each segment:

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

`ask` sends a prompt to the on-device model and prints the answer as it arrives:

```console
$ go run github.com/pottekkat/macml/examples/ask@latest -system "Answer in Spanish." "What is the capital of Japan?"
La capital de Japón es Tokio.
```

## Errors

Client methods return errors that match one of these with `errors.Is`:

| Error | Meaning |
| --- | --- |
| `macml.ErrInvalidInput` | The input was rejected, for example a missing file, an image macOS can't decode, or an unsupported language. |
| `macml.ErrUnavailable` | The framework or a model it needs isn't available on this Mac, for example a translation language that isn't downloaded, a speech model that isn't installed, or the language model with Apple Intelligence turned off. |
| `macml.ErrFramework` | The Apple framework returned an error. |
| `macml.ErrHelper` | The helper process failed or exited. The next call starts a new one. |
| `macml.ErrClosed` | The client was closed. |
| `macml.ErrUnsupportedPlatform` | macml doesn't run on this OS or architecture. |

Context errors come back unchanged, so `errors.Is(err, context.DeadlineExceeded)` works too. For framework errors, `*macml.Error` holds the `NSError` domain and code:

```go
if e, ok := errors.AsType[*macml.Error](err); ok && errors.Is(err, macml.ErrFramework) {
	log.Printf("%s error %d", e.Domain, e.FrameworkCode)
}
```

## How it works

Apple's frameworks have Swift and Objective-C APIs, and some of them, like the newer Vision requests and Translation, are Swift only. Go can't call Swift directly.

So each client runs a helper: a small Swift program that calls the framework. The client and the helper exchange JSON-RPC 2.0 messages, one per line, over the helper's standard input and output. The helper is built for arm64 and embedded in the Go module with `go:embed`. On first use it's written to the user cache directory (`~/Library/Caches/macml/<hash>/`); after that, macml checks its SHA-256 and reuses it.

A client starts one helper and sends it every request, so it's safe for concurrent use. Cancelling a context cancels the request in the helper, and the client stays usable. If the helper crashes, the call that was running gets `macml.ErrHelper` and the next call starts a fresh helper. `Close` stops the helper. If your program exits without calling `Close`, the helper exits by itself when its standard input closes.

A round trip to the helper takes under 0.1 ms, far less than the inference itself. In exchange, your build has no cgo, and a crash inside a framework can't crash your program.

### Configuration

`NewClient` takes a `*macml.Config`. `nil` uses the defaults.

```go
c, err := vision.NewClient(ctx, &macml.Config{
	CacheDir: "/var/lib/myapp/macml", // where the embedded helper is written
})
```

To run a helper you built yourself, set `Config.HelperPath` or the `MACML_HELPER_PATH` environment variable to its absolute path.

## Development

The helper's Swift sources are in [`swift/`](swift). The built binary is committed so that `go get` works without Xcode.

```sh
make check          # gofumpt, go fix, go mod tidy, golangci-lint, swift-format, tests, govulncheck
make helper         # rebuild internal/helper/macml-helper from swift/
make verify-helper  # check the committed helper matches the sources
```

The helper build is reproducible. Built with the toolchain recorded in [`swift/toolchain.txt`](swift/toolchain.txt), the sources produce the committed binary byte for byte, and CI checks that they do. A pull request that changes the Swift code should include the rebuilt binary.

CI runs lint and unit tests on GitHub's Linux runners. The tests that call Apple's frameworks need a Mac with Apple silicon and run on a self-hosted runner. Translation and speech tests skip languages that aren't installed, and `fm` tests skip when the language model is unavailable.

## License

[MIT](LICENSE)
