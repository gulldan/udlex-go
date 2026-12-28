**English** · [Русский](README.ru.md) · [简体中文](README.zh-CN.md)

# udlex for Go

Turn a slice of tokens into dictionary forms. The bundled example maps
`[cats mice unknown]` to `[cat mouse unknown]`. You supply the tokens.
The [Rust engine](https://github.com/gulldan/udlex) runs offline once the dictionary is in place.

I [built the cgo bridge](https://github.com/gulldan/udlex-go/commit/5378e74de5336ceaa34697f701adb0340eb77690) to pass words to Rust in batches
and reuse the output buffer between calls.

## Try the example

Use Go 1.24 or later, a C compiler and `CGO_ENABLED=1`. This module includes
static libraries for Linux with glibc and macOS on amd64 and arm64. For Linux
with musl (Alpine) on amd64, add `-tags musl` to Go test and build commands.

```sh
git clone --branch v1.0.1 --depth 1 https://github.com/gulldan/udlex-go.git
cd udlex-go
CGO_ENABLED=1 go test -run '^Example$' -v
```

A passing test prints `PASS`. Go compares the output of
[Example](example_test.go) with `[cat mouse unknown]` using the
[small test dictionary](testdata/smoke-bundle) in this checkout.
No separate download is needed for this test.

```go
package main

import (
	"fmt"
	"log"

	"github.com/gulldan/udlex-go"
)

func main() {
	lexicon, err := udlex.Load("testdata/smoke-bundle", "eng")
	if err != nil {
		log.Fatal(err)
	}
	defer lexicon.Close()

	lemmas, err := lexicon.Lemmatize([]string{"cats", "mice", "unknown"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(lemmas) // [cat mouse unknown]
}
```

## Add the package to your project

Run this in your own Go module. The import path ends in `udlex-go` and the
package name is `udlex`.

```sh
go get github.com/gulldan/udlex-go@v1.0.1
```

The module and the dictionaries have separate versions. This example pairs
**Go module v1.0.1** with a **v1.0.0 dictionary** from the
[udlex release](https://github.com/gulldan/udlex/releases/tag/v1.0.0).
The release's `DICTIONARIES.json` lists the available languages.
For Russian, download the archive in the directory where the app will run.

```sh
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.0.0/udlex-dict-rus-1.0.0-bundle.tar.gz
tar -xzf udlex-dict-rus-1.0.0-bundle.tar.gz
```

The archive extracts to `bundle/rus`. Replace the example's call to `Load`
with `udlex.Load("bundle", "rus")` and pass Russian tokens. The first
argument is the **parent** directory, the second is an ISO 639-3 language code.
You can extract several archives under the same parent.

- `udlex.LoadInstalled("rus")` uses `UDLEX_BUNDLE`, defaulting to `./bundle`.
- Load trusted dictionaries once, leave their files unchanged and share the
  lexicon across goroutines. Call `Close` after all readers have finished.
- Pass `udlex.WithoutRules()` to `Load` to leave unknown words unchanged.
  See [load options](lexicon.go) and [more examples](example_test.go).

## Native builds and licenses

[Native build instructions](native/README.md) cover the Rust revision,
target platforms and archive checksums. The Go binding uses the [MIT license](LICENSE).

Dictionaries carry their own licenses and attribution in `bundle/<iso>/LICENSES`.
Keep them when redistributing a dictionary and follow the terms for that language.
Archives with `-nc` after the language code, including
`udlex-dict-eng-nc-1.0.0-bundle.tar.gz`, are for **non-commercial use only**.
