[English](https://github.com/gulldan/udlex-go/blob/master/README.md) · [Русский](https://github.com/gulldan/udlex-go/blob/master/README.ru.md) · [简体中文](https://github.com/gulldan/udlex-go/blob/master/README.zh-CN.md) · **Español** · [日本語](https://github.com/gulldan/udlex-go/blob/master/README.ja.md) · [Deutsch](https://github.com/gulldan/udlex-go/blob/master/README.de.md)

# udlex para Go

[![Go Reference](https://pkg.go.dev/badge/github.com/gulldan/udlex-go.svg)](https://pkg.go.dev/github.com/gulldan/udlex-go) [![CI](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/gulldan/udlex-go/blob/master/LICENSE)

**Biblioteca de Go para [udlex](https://github.com/gulldan/udlex), un lematizador rápido para 224 idiomas.** Convierte cada palabra de un texto tokenizado en su forma de diccionario: `mice were running` pasa a ser `mouse be run`. Sirve para encontrar palabras flexionadas en un buscador o para contarlas en un corpus. Funciona en local, en la CPU, y da siempre la misma respuesta para la misma entrada.

## Instalación

Ejecuta estos comandos en tu módulo de Go. En un directorio vacío, ejecuta antes `go mod init example`.

```sh
go get github.com/gulldan/udlex-go@v1.2.2
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.2.1/udlex-dict-eng-nc-1.2.1-bundle.tar.gz
tar -xzf udlex-dict-eng-nc-1.2.1-bundle.tar.gz
```

El módulo y su motor comparten versión, y v1.2.2 lee todos los diccionarios publicados hasta ahora, de v1.0.0 a v1.2.1.

**El diccionario de inglés es solo para uso no comercial.** Los de alemán, español, francés, portugués, ruso y japonés tienen la licencia CC BY-SA 4.0, que permite el uso comercial según sus condiciones. Consulta la [licencia de cada idioma](https://github.com/gulldan/udlex/blob/main/docs/languages.md).

Necesitas Go 1.24 o posterior, un compilador de C y `CGO_ENABLED=1`. Plataformas compatibles:

| Sistema | amd64 | arm64 | Compilación |
| --- | --- | --- | --- |
| Linux con glibc | sí | sí | `go build` |
| Linux con musl (Alpine) | sí | no | `go build -tags musl` |
| macOS | sí | sí | `go build` |
| Windows | no | no | — |

## Uso

Guarda este código como `main.go` junto al directorio `bundle` que has descomprimido y ejecuta `go run .`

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

- Carga el diccionario una sola vez y compártelo entre goroutines. Llama a `Close` cuando todas hayan terminado. No modifiques los archivos del diccionario mientras esté abierto.
- `udlex.LoadInstalled("eng")` toma el directorio de `UDLEX_BUNDLE` o, si no está definida, usa `./bundle`.
- `LemmatizeContext(tokens, nil, true)` también tiene en cuenta las palabras vecinas: `the left side` se queda en `the left side`, mientras que `Lemmatize` devuelve `the leave side`.
- `LemmatizeWithInfo` indica además si la respuesta viene del diccionario o es una suposición. [Todas las funciones](https://pkg.go.dev/github.com/gulldan/udlex-go)

## Idiomas y licencias

La [tabla de idiomas](https://github.com/gulldan/udlex/blob/main/docs/languages.md) indica el código, la licencia, el tamaño y la precisión de los 224 diccionarios. Para el ruso, sustituye `eng-nc` por `rus` en las dos líneas de descarga y llama a `udlex.Load("bundle", "rus")`. Un mismo directorio `bundle` puede contener varios diccionarios.

Los archivos con `-nc` en el nombre son **solo para uso no comercial**. Si distribuyes un diccionario con tu programa, respeta su licencia y conserva `bundle/<iso>/LICENSES`.

## Limitaciones

- **Entrada.** Debes pasar tokens. El módulo no divide el texto en palabras ni en oraciones.
- **Palabras ambiguas.** `Lemmatize` analiza cada palabra por separado. `LemmatizeContext` mira además hasta dos palabras a cada lado, como `lemmatize` en Python, y aun así puede elegir mal el lema.
- **Palabras desconocidas.** La mayoría de los diccionarios intenta adivinar el lema. Pasa `udlex.WithoutRules()` a `Load` para dejarlas sin cambios.
- **Precisión.** Va de menos del 40 % a casi el 100 %, según el idioma.

## Bibliotecas nativas

El módulo incluye el motor de Rust como bibliotecas estáticas, por lo que no necesitas instalar Rust. Para compilarlas tú mismo, sigue las [instrucciones](https://github.com/gulldan/udlex-go/blob/master/native/README.md). La CI comprueba sus [sumas SHA-256](https://github.com/gulldan/udlex-go/blob/master/lib/SHA256SUMS).

## Licencia

El código se publica bajo la [licencia MIT](https://github.com/gulldan/udlex-go/blob/master/LICENSE). Las bibliotecas estáticas contienen [paquetes de Rust de terceros](https://github.com/gulldan/udlex-go/blob/master/native/licenses/CRATES.txt) con sus propias licencias.
