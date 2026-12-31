[English](https://github.com/gulldan/udlex-go/blob/master/README.md) · [Русский](https://github.com/gulldan/udlex-go/blob/master/README.ru.md) · **简体中文** · [Español](https://github.com/gulldan/udlex-go/blob/master/README.es.md) · [日本語](https://github.com/gulldan/udlex-go/blob/master/README.ja.md) · [Deutsch](https://github.com/gulldan/udlex-go/blob/master/README.de.md)

# udlex 的 Go 绑定

[![Go Reference](https://pkg.go.dev/badge/github.com/gulldan/udlex-go.svg)](https://pkg.go.dev/github.com/gulldan/udlex-go) [![CI](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/gulldan/udlex-go/blob/master/LICENSE)

**[udlex](https://github.com/gulldan/udlex) 的 Go 绑定。udlex 是一款支持 224 种语言的快速词形还原工具。** 它把已分词文本中的每个词还原为词典形式：`mice were running` 会变成 `mouse be run`。可以用它在搜索中匹配同一个词的不同形式，或统计词语在语料库中的出现次数。它在本地 CPU 上运行，相同的输入始终得到相同的结果。

## 安装

在您的 Go 模块中运行以下命令。如果是空目录，请先运行 `go mod init example`。

```sh
go get github.com/gulldan/udlex-go@v1.2.2
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.2.1/udlex-dict-eng-nc-1.2.1-bundle.tar.gz
tar -xzf udlex-dict-eng-nc-1.2.1-bundle.tar.gz
```

模块与其内置引擎的版本号一致。v1.2.2 可以读取迄今发布的所有词典，即 v1.0.0 至 v1.2.1。

**英语词典仅限非商业用途。** 德语、西班牙语、法语、葡萄牙语、俄语和日语词典采用 CC BY-SA 4.0 许可证，在遵守其条款的前提下可用于商业用途。请查看[各语言的许可证](https://github.com/gulldan/udlex/blob/main/docs/languages.md)。

需要 Go 1.24 或更高版本、C 编译器以及 `CGO_ENABLED=1`。支持的平台：

| 系统 | amd64 | arm64 | 构建命令 |
| --- | --- | --- | --- |
| Linux（glibc） | 支持 | 支持 | `go build` |
| Linux（musl，如 Alpine） | 支持 | 不支持 | `go build -tags musl` |
| macOS | 支持 | 支持 | `go build` |
| Windows | 不支持 | 不支持 | — |

## 使用

将以下代码保存为 `main.go`，与解压得到的 `bundle` 目录放在一起，然后运行 `go run .`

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

- 词典只需加载一次，可供多个 goroutine 共享。请在所有 goroutine 用完后再调用 `Close`。词典打开期间不要修改其文件。
- `udlex.LoadInstalled("eng")` 使用环境变量 `UDLEX_BUNDLE` 指定的目录；如果未设置，则使用 `./bundle`。
- `LemmatizeContext(tokens, nil, true)` 还会参考相邻的词：`the left side` 仍为 `the left side`，而 `Lemmatize` 返回 `the leave side`。
- `LemmatizeWithInfo` 还会说明结果来自词典还是推测。[全部函数](https://pkg.go.dev/github.com/gulldan/udlex-go)

## 语言和许可证

[语言表](https://github.com/gulldan/udlex/blob/main/docs/languages.md)列出了全部 224 部词典的代码、许可证、大小和准确率。如需使用俄语，请将两行下载命令中的 `eng-nc` 替换为 `rus`，并调用 `udlex.Load("bundle", "rus")`。多部词典可以放在同一个 `bundle` 目录中。

名称中带有 `-nc` 的归档**仅限非商业用途**。如果随程序一起分发词典，请遵守其许可证，并保留 `bundle/<iso>/LICENSES`。

## 限制

- **输入。** 请传入已切分好的词。本模块不负责分词或分句。
- **有歧义的词。** `Lemmatize` 单独处理每个词。`LemmatizeContext` 还会参考前后最多各两个词，与 Python 的 `lemmatize` 相同，但仍可能选错词元。
- **未知词。** 大多数词典会推测其词典形式。如需原样保留未知词，请向 `Load` 传入 `udlex.WithoutRules()`。
- **准确率。** 因语言而异，从不足 40% 到接近 100%。

## 原生库

模块以静态库的形式包含 Rust 引擎，因此无需安装 Rust。如需自行构建，请参阅[构建说明](https://github.com/gulldan/udlex-go/blob/master/native/README.md)。CI 会校验这些库的 [SHA-256 校验和](https://github.com/gulldan/udlex-go/blob/master/lib/SHA256SUMS)。

## 许可证

代码采用 [MIT 许可证](https://github.com/gulldan/udlex-go/blob/master/LICENSE)。静态库中包含[第三方 Rust 包](https://github.com/gulldan/udlex-go/blob/master/native/licenses/CRATES.txt)，它们适用各自的许可证。
