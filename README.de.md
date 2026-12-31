[English](https://github.com/gulldan/udlex-go/blob/master/README.md) · [Русский](https://github.com/gulldan/udlex-go/blob/master/README.ru.md) · [简体中文](https://github.com/gulldan/udlex-go/blob/master/README.zh-CN.md) · [Español](https://github.com/gulldan/udlex-go/blob/master/README.es.md) · [日本語](https://github.com/gulldan/udlex-go/blob/master/README.ja.md) · **Deutsch**

# udlex für Go

[![Go Reference](https://pkg.go.dev/badge/github.com/gulldan/udlex-go.svg)](https://pkg.go.dev/github.com/gulldan/udlex-go) [![CI](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/gulldan/udlex-go/actions/workflows/ci.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/gulldan/udlex-go/blob/master/LICENSE)

**Go-Anbindung für [udlex](https://github.com/gulldan/udlex), einen schnellen Lemmatisierer für 224 Sprachen.** Sie führt jedes Wort eines tokenisierten Textes auf seine Grundform zurück: Aus `mice were running` wird `mouse be run`. Damit lassen sich flektierte Wörter in einer Suche finden oder in einem Korpus zählen. Die Bibliothek läuft lokal auf der CPU und liefert für dieselbe Eingabe immer dasselbe Ergebnis.

## Installation

Führen Sie diese Befehle in Ihrem Go-Modul aus. In einem leeren Verzeichnis führen Sie zuerst `go mod init example` aus.

```sh
go get github.com/gulldan/udlex-go@v1.2.2
curl -fLO https://github.com/gulldan/udlex/releases/download/v1.2.1/udlex-dict-eng-nc-1.2.1-bundle.tar.gz
tar -xzf udlex-dict-eng-nc-1.2.1-bundle.tar.gz
```

Das Modul und die enthaltene Engine haben dieselbe Version. v1.2.2 liest alle bisher veröffentlichten Wörterbücher, von v1.0.0 bis v1.2.1.

**Das englische Wörterbuch darf nur nicht kommerziell genutzt werden.** Die Wörterbücher für Deutsch, Spanisch, Französisch, Portugiesisch, Russisch und Japanisch stehen unter CC BY-SA 4.0. Diese Lizenz erlaubt die kommerzielle Nutzung zu ihren Bedingungen. [Lizenzen aller Sprachen](https://github.com/gulldan/udlex/blob/main/docs/languages.md)

Sie benötigen Go 1.24 oder neuer, einen C-Compiler und `CGO_ENABLED=1`. Unterstützte Plattformen:

| System | amd64 | arm64 | Build |
| --- | --- | --- | --- |
| Linux mit glibc | ja | ja | `go build` |
| Linux mit musl (Alpine) | ja | nein | `go build -tags musl` |
| macOS | ja | ja | `go build` |
| Windows | nein | nein | — |

## Verwendung

Speichern Sie den Code als `main.go` neben dem entpackten Verzeichnis `bundle` und führen Sie `go run .` aus.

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

- Laden Sie ein Wörterbuch einmal und verwenden Sie es in beliebig vielen Goroutinen. Rufen Sie `Close` erst auf, wenn alle fertig sind. Ändern Sie die Wörterbuchdateien nicht, solange das Wörterbuch geöffnet ist.
- `udlex.LoadInstalled("eng")` verwendet das Verzeichnis aus `UDLEX_BUNDLE` oder, falls die Variable nicht gesetzt ist, `./bundle`.
- `LemmatizeContext(tokens, nil, true)` berücksichtigt auch die Nachbarwörter: `the left side` bleibt `the left side`, während `Lemmatize` `the leave side` liefert.
- `LemmatizeWithInfo` zeigt zusätzlich, ob ein Ergebnis aus dem Wörterbuch stammt oder geraten ist. [Alle Funktionen](https://pkg.go.dev/github.com/gulldan/udlex-go)

## Sprachen und Lizenzen

Die [Sprachtabelle](https://github.com/gulldan/udlex/blob/main/docs/languages.md) nennt Code, Lizenz, Größe und Genauigkeit aller 224 Wörterbücher. Für Russisch ersetzen Sie `eng-nc` in den beiden Download-Zeilen durch `rus` und rufen `udlex.Load("bundle", "rus")` auf. Ein Verzeichnis `bundle` kann mehrere Wörterbücher enthalten.

Archive mit `-nc` im Namen sind **nur für die nicht kommerzielle Nutzung** bestimmt. Wenn Sie ein Wörterbuch mit Ihrem Programm ausliefern, halten Sie dessen Lizenz ein und behalten Sie `bundle/<iso>/LICENSES` bei.

## Einschränkungen

- **Eingabe.** Übergeben Sie Tokens. Das Modul zerlegt Text nicht in Wörter oder Sätze.
- **Mehrdeutige Wörter.** `Lemmatize` betrachtet jedes Wort einzeln. `LemmatizeContext` berücksichtigt zusätzlich bis zu zwei Wörter auf jeder Seite, wie `lemmatize` in Python, und kann trotzdem das falsche Lemma wählen.
- **Unbekannte Wörter.** Die meisten Wörterbücher erraten die Grundform. Übergeben Sie `udlex.WithoutRules()` an `Load`, damit unbekannte Wörter unverändert bleiben.
- **Genauigkeit.** Sie reicht je nach Sprache von unter 40 % bis fast 100 %.

## Native Bibliotheken

Das Modul enthält die Rust-Engine als statische Bibliotheken, daher benötigen Sie kein Rust. Wenn Sie sie selbst bauen möchten, folgen Sie der [Anleitung](https://github.com/gulldan/udlex-go/blob/master/native/README.md). Die CI prüft ihre [SHA-256-Summen](https://github.com/gulldan/udlex-go/blob/master/lib/SHA256SUMS).

## Lizenz

Der Code steht unter der [MIT-Lizenz](https://github.com/gulldan/udlex-go/blob/master/LICENSE). Die statischen Bibliotheken enthalten [Rust-Pakete von Drittanbietern](https://github.com/gulldan/udlex-go/blob/master/native/licenses/CRATES.txt) mit eigenen Lizenzen.
