[English](README.md) · **Русский** · [简体中文](README.zh-CN.md)

# udlex для Go

Пакет принимает список слов и возвращает их начальные формы.
В примере `[cats mice unknown]` превращается в `[cat mouse unknown]`.
Вы разбиваете текст на слова. После установки словаря
[движок на Rust](https://github.com/gulldan/udlex) работает без сети.

Я [связал Go с Rust через cgo](https://github.com/gulldan/udlex-go/commit/5378e74de5336ceaa34697f701adb0340eb77690), чтобы передавать слова пакетами
и использовать один выходной буфер для нескольких вызовов.

## Запуск примера

Нужны Go 1.24 или новее, компилятор C и `CGO_ENABLED=1`. В модуль входят
статические библиотеки для Linux с glibc и macOS на amd64 и arm64.
Для Linux с musl (Alpine) на amd64 добавьте `-tags musl` к командам
тестирования и сборки.

```sh
git clone --branch v1.0.1 --depth 1 https://github.com/gulldan/udlex-go.git
cd udlex-go
CGO_ENABLED=1 go test -run '^Example$' -v
```

При успехе вы увидите `PASS`. Go сравнивает вывод функции
[Example](example_test.go) с `[cat mouse unknown]`. В репозитории уже есть
[небольшой тестовый словарь](testdata/smoke-bundle), поэтому для этой
проверки ничего дополнительно скачивать не нужно.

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

## Подключение к проекту

В каталоге своего Go-модуля выполните команду ниже. Путь импорта заканчивается
на `udlex-go`, а имя пакета в коде — `udlex`.

```sh
go get github.com/gulldan/udlex-go@v1.0.1
```

У модуля и словарей разные версии. В этом примере **модуль Go v1.0.1** работает
со **словарём v1.0.0** из [релиза udlex](https://github.com/gulldan/udlex/releases/tag/v1.0.0).
Список языков есть в файле `DICTIONARIES.json` того же релиза.
Чтобы подключить русский язык, скачайте архив в рабочий каталог приложения.

```sh
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.0.0/udlex-dict-rus-1.0.0-bundle.tar.gz
tar -xzf udlex-dict-rus-1.0.0-bundle.tar.gz
```

После распаковки появится каталог `bundle/rus`. Замените вызов `Load`
в примере на `udlex.Load("bundle", "rus")` и передайте русские слова.
Первый аргумент — **родительский каталог**, второй — код языка ISO 639-3.
В один каталог можно распаковать несколько словарей.

- `udlex.LoadInstalled("rus")` берёт путь из `UDLEX_BUNDLE`, по умолчанию — `./bundle`.
- Загружайте словарь из доверенного источника один раз. Пока он открыт,
  не меняйте файлы. Один объект можно использовать из нескольких горутин.
  Вызовите `Close`, когда все они закончат чтение.
- Чтобы оставлять незнакомые слова без изменений, передайте в `Load`
  параметр `udlex.WithoutRules()`. См. [параметры загрузки](lexicon.go)
  и [другие примеры](example_test.go).

## Сборка и лицензии

В [инструкции по сборке](native/README.md) указаны версия исходников Rust,
целевые платформы и порядок проверки контрольных сумм. Код привязки для Go
распространяется по лицензии [MIT](LICENSE).

У словарей свои лицензии и сведения об авторах в `bundle/<iso>/LICENSES`.
При распространении словаря сохраните эти сведения и соблюдайте условия
лицензии выбранного языка. Архивы с `-nc` после кода языка, включая
`udlex-dict-eng-nc-1.0.0-bundle.tar.gz`, разрешены **только для некоммерческого использования**.
