[English](https://github.com/gulldan/udlex-go/blob/master/README.md) · [Русский](https://github.com/gulldan/udlex-go/blob/master/README.ru.md) · [简体中文](https://github.com/gulldan/udlex-go/blob/master/README.zh-CN.md) · [Español](https://github.com/gulldan/udlex-go/blob/master/README.es.md) · **日本語** · [Deutsch](https://github.com/gulldan/udlex-go/blob/master/README.de.md)

# Go 版 udlex

[![Go Reference](https://pkg.go.dev/badge/github.com/gulldan/udlex-go.svg)](https://pkg.go.dev/github.com/gulldan/udlex-go) [![CI](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/gulldan/udlex-go/blob/master/LICENSE)

**224 言語に対応した高速な見出し語化ツール [udlex](https://github.com/gulldan/udlex) の Go バインディングです。** トークンに分割済みのテキストの各単語を辞書形に変換します。たとえば `mice were running` は `mouse be run` になります。検索で活用形の異なる単語を一致させたり、コーパス内の単語を数えたりする用途に使えます。ローカルの CPU で動作し、同じ入力には常に同じ結果を返します。

## インストール

Go モジュールのディレクトリで次のコマンドを実行します。空のディレクトリでは、先に `go mod init example` を実行してください。

```sh
go get github.com/gulldan/udlex-go@v1.2.2
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.2.1/udlex-dict-eng-nc-1.2.1-bundle.tar.gz
tar -xzf udlex-dict-eng-nc-1.2.1-bundle.tar.gz
```

モジュールと内蔵エンジンのバージョンは共通です。v1.2.2 は、これまでに公開されたすべての辞書（v1.0.0 から v1.2.1 まで）を読み込めます。

**英語辞書は非商用利用に限られます。** ドイツ語、スペイン語、フランス語、ポルトガル語、ロシア語、日本語の辞書は CC BY-SA 4.0 で提供され、その条件に従えば商用利用も可能です。[各言語のライセンス](https://github.com/gulldan/udlex/blob/main/docs/languages.md)を確認してください。

Go 1.24 以降、C コンパイラ、`CGO_ENABLED=1` が必要です。対応プラットフォームは次のとおりです。

| システム | amd64 | arm64 | ビルド |
| --- | --- | --- | --- |
| Linux（glibc） | 対応 | 対応 | `go build` |
| Linux（musl、Alpine など） | 対応 | 非対応 | `go build -tags musl` |
| macOS | 対応 | 対応 | `go build` |
| Windows | 非対応 | 非対応 | — |

## 使い方

次のコードを、展開した `bundle` ディレクトリと同じ場所に `main.go` として保存し、`go run .` を実行します。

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

- 辞書は一度だけ読み込み、複数のゴルーチンで共有できます。`Close` は、すべてのゴルーチンが使い終わってから呼び出してください。辞書を開いている間は、辞書ファイルを変更しないでください。
- `udlex.LoadInstalled("eng")` は環境変数 `UDLEX_BUNDLE` のディレクトリを使います。未設定の場合は `./bundle` を使います。
- `LemmatizeContext(tokens, nil, true)` は隣の単語も考慮します。`the left side` は `the left side` のままですが、`Lemmatize` は `the leave side` を返します。
- `LemmatizeWithInfo` では、結果が辞書にあるものか推測によるものかもわかります。[すべての関数](https://pkg.go.dev/github.com/gulldan/udlex-go)

## 言語とライセンス

[言語の一覧表](https://github.com/gulldan/udlex/blob/main/docs/languages.md)に、全 224 辞書のコード、ライセンス、サイズ、精度を掲載しています。ロシア語を使う場合は、ダウンロード用の 2 行の `eng-nc` を `rus` に置き換え、`udlex.Load("bundle", "rus")` を呼び出します。1 つの `bundle` ディレクトリに複数の辞書を置けます。

名前に `-nc` が付くアーカイブは**非商用利用に限られます**。辞書をプログラムに同梱して配布する場合は、辞書のライセンスに従い、`bundle/<iso>/LICENSES` を残してください。

## 制限事項

- **入力。** トークンを渡してください。このモジュールはテキストを単語や文に分割しません。
- **曖昧な単語。** `Lemmatize` は単語を 1 つずつ個別に処理します。`LemmatizeContext` は Python の `lemmatize` と同じく前後 2 単語までを参照しますが、見出し語を誤ることもあります。
- **未知語。** ほとんどの辞書は見出し語を推測します。未知語をそのまま残すには、`Load` に `udlex.WithoutRules()` を渡します。
- **精度。** 言語により、40% 未満からほぼ 100% まで幅があります。

## ネイティブライブラリ

Rust エンジンは静的ライブラリとしてモジュールに含まれているため、Rust のインストールは不要です。自分でビルドする場合は[手順](https://github.com/gulldan/udlex-go/blob/master/native/README.md)を参照してください。CI がライブラリの [SHA-256 チェックサム](https://github.com/gulldan/udlex-go/blob/master/lib/SHA256SUMS)を検証します。

## ライセンス

コードは [MIT ライセンス](https://github.com/gulldan/udlex-go/blob/master/LICENSE)で提供されます。静的ライブラリには[サードパーティの Rust クレート](https://github.com/gulldan/udlex-go/blob/master/native/licenses/CRATES.txt)が含まれ、それぞれのライセンスが適用されます。
