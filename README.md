**English** · [Русский](https://github.com/gulldan/udlex-go/blob/master/README.ru.md) · [简体中文](https://github.com/gulldan/udlex-go/blob/master/README.zh-CN.md) · [Español](https://github.com/gulldan/udlex-go/blob/master/README.es.md) · [日本語](https://github.com/gulldan/udlex-go/blob/master/README.ja.md) · [Deutsch](https://github.com/gulldan/udlex-go/blob/master/README.de.md)

# udlex for Go

[![Go Reference](https://pkg.go.dev/badge/github.com/gulldan/udlex-go.svg)](https://pkg.go.dev/github.com/gulldan/udlex-go) [![CI](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/gulldan/udlex-go/blob/master/LICENSE)

**Go bindings for [udlex](https://github.com/gulldan/udlex), a fast lemmatizer for 224 languages.** It turns each word of a tokenized text into its dictionary form: `mice were running` becomes `mouse be run`. Use it to match inflected words in search or to count them in a corpus. It runs locally on a CPU and gives the same answer for the same input.

## Install

Run this in your Go module. In an empty directory, run `go mod init example` first.

```sh
go get github.com/gulldan/udlex-go@v1.2.2
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.2.1/udlex-dict-eng-nc-1.2.1-bundle.tar.gz
tar -xzf udlex-dict-eng-nc-1.2.1-bundle.tar.gz
```

The module and its engine share a version, and v1.2.2 reads every dictionary released so far, from v1.0.0 to v1.2.1.

**The English dictionary is for non-commercial use only.** German, Spanish, French, Portuguese, Russian and Japanese are under CC BY-SA 4.0, which allows commercial use under its terms. See the [license of every language](https://github.com/gulldan/udlex/blob/main/docs/languages.md).

You need Go 1.24 or later, a C compiler and `CGO_ENABLED=1`. Supported platforms:

| System | amd64 | arm64 | Build |
| --- | --- | --- | --- |
| Linux with glibc | yes | yes | `go build` |
| Linux with musl (Alpine) | yes | no | `go build -tags musl` |
| macOS | yes | yes | `go build` |
| Windows | no | no | — |

## Use

Save this as `main.go` next to the `bundle` directory that you unpacked, and run `go run .`

```go
package main

import (
	"fmt"
	"log"

	"github.com/gulldan/udlex-go"
)

func main() {
	lexicon, err := udlex.Load("bundle", "eng")
	if err != nil {
		log.Fatal(err)
	}
	defer lexicon.Close()

	lemmas, err := lexicon.Lemmatize([]string{"mice", "were", "running"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(lemmas) // [mouse be run]
}
```

- Load a dictionary once and share the lexicon across goroutines. Call `Close` after all of them have finished. Do not change the dictionary files while it is open.
- `udlex.LoadInstalled("eng")` takes the directory from `UDLEX_BUNDLE`, or `./bundle` if it is not set.
- `LemmatizeContext(tokens, nil, true)` also looks at neighbouring words: `the left side` stays `the left side`, while `Lemmatize` returns `the leave side`.
- `LemmatizeWithInfo` also tells a dictionary answer from a guess. [All functions](https://pkg.go.dev/github.com/gulldan/udlex-go)

## Languages and licenses

The [language table](https://github.com/gulldan/udlex/blob/main/docs/languages.md) lists the code, license, size and accuracy of all 224 dictionaries. For Russian, replace `eng-nc` with `rus` in the two download lines and call `udlex.Load("bundle", "rus")`. Several dictionaries can share one `bundle` directory.

Archives with `-nc` in the name are for **non-commercial use only**. If you ship a dictionary with your program, follow its license and keep `bundle/<iso>/LICENSES`.

## Limitations

- **Input.** Supply tokens. The module does not split text into words or sentences.
- **Ambiguous words.** `Lemmatize` looks at each word alone. `LemmatizeContext` also looks at up to two words on each side, as `lemmatize` does in Python, and can still choose the wrong lemma.
- **Unknown words.** Most dictionaries guess the lemma. Pass `udlex.WithoutRules()` to `Load` to keep unknown words unchanged.
- **Accuracy.** It ranges from under 40% to nearly 100% depending on the language.

## Native libraries

The module includes the Rust engine as static libraries, so you do not need Rust. To build them yourself, follow the [instructions](https://github.com/gulldan/udlex-go/blob/master/native/README.md). CI checks their [SHA-256 sums](https://github.com/gulldan/udlex-go/blob/master/lib/SHA256SUMS).

## License

The code is under the [MIT license](https://github.com/gulldan/udlex-go/blob/master/LICENSE). The static libraries contain [third-party crates](https://github.com/gulldan/udlex-go/blob/master/native/licenses/CRATES.txt) under their own licenses.
