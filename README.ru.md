[English](https://github.com/gulldan/udlex-go/blob/master/README.md) · **Русский** · [简体中文](https://github.com/gulldan/udlex-go/blob/master/README.zh-CN.md) · [Español](https://github.com/gulldan/udlex-go/blob/master/README.es.md) · [日本語](https://github.com/gulldan/udlex-go/blob/master/README.ja.md) · [Deutsch](https://github.com/gulldan/udlex-go/blob/master/README.de.md)

# udlex для Go

[![Go Reference](https://pkg.go.dev/badge/github.com/gulldan/udlex-go.svg)](https://pkg.go.dev/github.com/gulldan/udlex-go) [![CI](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/gulldan/udlex-go/blob/master/LICENSE)

**Библиотека Go для [udlex](https://github.com/gulldan/udlex), быстрого лемматизатора для 224 языков.** Она приводит каждое слово текста, разбитого на токены, к начальной форме: `mice were running` превращается в `mouse be run`. Это помогает искать слова в любой форме и подсчитывать их в корпусе текстов. Библиотека работает локально на обычном процессоре и на одинаковый ввод всегда даёт одинаковый ответ.

## Установка

Выполните команды в своём модуле Go. В пустом каталоге сначала запустите `go mod init example`.

```sh
go get github.com/gulldan/udlex-go@v1.2.2
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.2.1/udlex-dict-eng-nc-1.2.1-bundle.tar.gz
tar -xzf udlex-dict-eng-nc-1.2.1-bundle.tar.gz
```

Версии модуля и движка внутри него совпадают. Модуль v1.2.2 читает все выпущенные словари, от v1.0.0 до v1.2.1.

**Английский словарь разрешено использовать только в некоммерческих целях.** У немецкого, испанского, французского, португальского, русского и японского словарей лицензия CC BY-SA 4.0: коммерческое использование разрешено на её условиях. [Лицензии всех языков](https://github.com/gulldan/udlex/blob/main/docs/languages.md)

Нужны Go 1.24 или новее, компилятор C и `CGO_ENABLED=1`. Поддерживаемые платформы:

| Система | amd64 | arm64 | Сборка |
| --- | --- | --- | --- |
| Linux с glibc | да | да | `go build` |
| Linux с musl (Alpine) | да | нет | `go build -tags musl` |
| macOS | да | да | `go build` |
| Windows | нет | нет | — |

## Использование

Сохраните код в файл `main.go` рядом с распакованным каталогом `bundle` и выполните `go run .`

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

- Загрузите словарь один раз и используйте его из любого числа горутин. Вызовите `Close`, когда все они закончат работу. Не меняйте файлы словаря, пока он открыт.
- `udlex.LoadInstalled("eng")` берёт каталог из переменной `UDLEX_BUNDLE`, а если она не задана — `./bundle`.
- `LemmatizeContext(tokens, nil, true)` учитывает и соседние слова: `the left side` остаётся `the left side`, а `Lemmatize` возвращает `the leave side`.
- `LemmatizeWithInfo` дополнительно показывает, взят ответ из словаря или угадан. [Все функции](https://pkg.go.dev/github.com/gulldan/udlex-go)

## Языки и лицензии

В [таблице языков](https://github.com/gulldan/udlex/blob/main/docs/languages.md) указаны код, лицензия, размер и точность каждого из 224 словарей. Для русского языка замените `eng-nc` на `rus` в двух строках загрузки и вызовите `udlex.Load("bundle", "rus")`. В одном каталоге `bundle` может лежать несколько словарей.

Архивы с `-nc` в названии предназначены **только для некоммерческого использования**. Если вы поставляете словарь вместе с программой, соблюдайте его лицензию и сохраните `bundle/<iso>/LICENSES`.

## Ограничения

- **Входные данные.** Передавайте готовые токены. Модуль не делит текст на слова и предложения.
- **Неоднозначные слова.** `Lemmatize` рассматривает каждое слово отдельно. `LemmatizeContext` смотрит ещё и на соседние слова, не больше двух с каждой стороны, как `lemmatize` в Python, и всё же может выбрать не ту лемму.
- **Незнакомые слова.** Большинство словарей угадывает начальную форму. Чтобы оставлять такие слова без изменений, передайте в `Load` параметр `udlex.WithoutRules()`.
- **Точность.** В зависимости от языка она составляет от менее 40% до почти 100%.

## Нативные библиотеки

Движок на Rust входит в модуль в виде статических библиотек, поэтому устанавливать Rust не нужно. Собрать их самостоятельно можно по [инструкции](https://github.com/gulldan/udlex-go/blob/master/native/README.md). CI проверяет их [суммы SHA-256](https://github.com/gulldan/udlex-go/blob/master/lib/SHA256SUMS).

## Лицензия

Код распространяется по [лицензии MIT](https://github.com/gulldan/udlex-go/blob/master/LICENSE). В статические библиотеки входят [сторонние пакеты Rust](https://github.com/gulldan/udlex-go/blob/master/native/licenses/CRATES.txt) со своими лицензиями.
