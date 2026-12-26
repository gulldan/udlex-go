[English](README.md) · [Русский](README.ru.md) · **简体中文**

# Go 版 udlex

输入一个由单词组成的切片，得到对应的词典基本形式。示例将
`[cats mice unknown]` 转换为 `[cat mouse unknown]`。请先把文本分词。
Go 包通过 cgo 调用 [Rust 引擎](https://github.com/gulldan/udlex)查询本地词典，
安装词典后即可离线运行。

## 运行示例

需要 Go 1.24 或更高版本、C 编译器和 `CGO_ENABLED=1`。模块包含适用于
amd64 和 arm64 的 Linux（glibc）和 macOS 静态库。在 amd64 的 Linux
（musl，例如 Alpine）上，测试和构建命令都要加上 `-tags musl`。

```sh
git clone --branch v1.0.1 --depth 1 https://github.com/gulldan/udlex-go.git
cd udlex-go
CGO_ENABLED=1 go test -run '^Example$' -v
```

测试成功时会显示 `PASS`。Go 将 [Example](example_test.go) 的输出与
`[cat mouse unknown]` 比较。仓库中已有[小型测试词典](testdata/smoke-bundle)，
运行本示例无需另行下载词典。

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

## 在项目中使用

在自己的 Go 模块中运行以下命令。导入路径以 `udlex-go` 结尾，代码中的包名为 `udlex`。

```sh
go get github.com/gulldan/udlex-go@v1.0.1
```

模块和词典分别发布。此示例使用 **Go 模块 v1.0.1** 和
[udlex 发布页](https://github.com/gulldan/udlex/releases/tag/v1.0.0)中的
**v1.0.0 词典**。同一发布页的 `DICTIONARIES.json` 列出所有可用语言。
以俄语为例，在应用的工作目录中下载归档文件。

```sh
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.0.0/udlex-dict-rus-1.0.0-bundle.tar.gz
tar -xzf udlex-dict-rus-1.0.0-bundle.tar.gz
```

解压后可得到 `bundle/rus`。将示例中的加载调用改为
`udlex.Load("bundle", "rus")`，并传入俄语单词。第一个参数是词典的**父目录**，
第二个参数是 ISO 639-3 语言代码。多个词典可以解压到同一父目录中。

- `udlex.LoadInstalled("rus")` 读取 `UDLEX_BUNDLE`，默认目录为 `./bundle`。
- 仅加载来源可信的词典。加载一次后可在多个 goroutine 之间共享，使用期间请保持文件不变。
  所有读取操作结束后再调用 `Close`。
- 要原样保留未登录词，请向 `Load` 传入 `udlex.WithoutRules()`。
  参见[加载选项](lexicon.go)和[更多示例](example_test.go)。

## 原生库构建和许可证

[原生库构建说明](native/README.md)包含 Rust 源码版本、目标平台和归档校验步骤。
Go 绑定采用 [MIT 许可证](LICENSE)。

词典的许可证和署名信息位于 `bundle/<iso>/LICENSES`。重新分发时请保留这些信息，
并遵守相应词典的许可证。语言代码后带 `-nc` 的归档文件（例如
`udlex-dict-eng-nc-1.0.0-bundle.tar.gz`）**仅限非商业用途**。
