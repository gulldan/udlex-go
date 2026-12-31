package udlex_test

import (
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gulldan/udlex-go"
)

// Frequent short words, which stay in the CPU cache.
const runningText = "Вчера вечером научные сотрудники института опубликовали результаты " +
	"новых исследований и рассказали журналистам о том как менялся климат " +
	"в северных областях страны за последние тридцать лет "

func benchTokens() []string {
	return strings.Fields(strings.Repeat("Мама мыла раму Кот спал котами детей неизвестное ", 40))
}

func report(b *testing.B, tokens int) {
	b.Helper()
	b.ReportMetric(float64(b.N*tokens)/b.Elapsed().Seconds(), "tokens/s")
}

// One cgo call per token: shows the cost of the boundary.
func BenchmarkLemma(b *testing.B) {
	lex := lexicon(b, "rus")
	tokens := benchTokens()
	b.ReportAllocs()
	index := 0
	for b.Loop() {
		if _, err := lex.Lemma(tokens[index%len(tokens)]); err != nil {
			b.Fatal(err)
		}
		index++
	}
	report(b, 1)
}

func BenchmarkKnows(b *testing.B) {
	lex := lexicon(b, "rus")
	tokens := benchTokens()
	b.ReportAllocs()
	index := 0
	for b.Loop() {
		if _, err := lex.Knows(tokens[index%len(tokens)]); err != nil {
			b.Fatal(err)
		}
		index++
	}
	report(b, 1)
}

// One cgo call per sentence.
func BenchmarkLemmatize(b *testing.B) {
	lex := lexicon(b, "rus")
	all := benchTokens()
	for _, size := range []int{1, 8, 32, 300} {
		tokens := all[:min(size, len(all))]
		b.Run(strconv.Itoa(len(tokens))+"_tokens", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := lex.Lemmatize(tokens); err != nil {
					b.Fatal(err)
				}
			}
			report(b, len(tokens))
		})
	}
}

// Reusing the slice leaves only the changed lemmas to allocate.
func BenchmarkLemmatizeInto(b *testing.B) {
	lex := lexicon(b, "rus")
	for name, tokens := range map[string][]string{
		"dictionary": benchTokens(),
		"text":       strings.Fields(strings.Repeat(runningText, 8)),
	} {
		b.Run(name, func(b *testing.B) {
			dst := make([]string, len(tokens))
			b.ReportAllocs()
			for b.Loop() {
				var err error
				if dst, err = lex.LemmatizeInto(dst, tokens); err != nil {
					b.Fatal(err)
				}
			}
			report(b, len(tokens))
		})
	}
}

func BenchmarkLemmatizeWithInfo(b *testing.B) {
	lex := lexicon(b, "rus")
	tokens := benchTokens()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := lex.LemmatizeWithInfo(tokens); err != nil {
			b.Fatal(err)
		}
	}
	report(b, len(tokens))
}

// TestAllocations checks that this does not allocate.
func BenchmarkAppendLemmatized(b *testing.B) {
	lex := lexicon(b, "rus")
	tokens := strings.Fields(strings.Repeat(runningText, 8))
	out := make([]byte, 0, 8192)
	b.ReportAllocs()
	for b.Loop() {
		var err error
		if out, err = lex.AppendLemmatized(out[:0], tokens, nil); err != nil {
			b.Fatal(err)
		}
	}
	report(b, len(tokens))
}

func BenchmarkLemmaSpanText(b *testing.B) {
	lex := lexicon(b, "rus")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := lex.LemmaSpanText("Нижнего Новгорода"); err != nil {
			b.Fatal(err)
		}
	}
}

// Goroutines share only the buffer pool on the hot path.
func BenchmarkLemmatizeParallel(b *testing.B) {
	lex := lexicon(b, "rus")
	tokens := benchTokens()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		dst := make([]string, len(tokens))
		for pb.Next() {
			var err error
			if dst, err = lex.LemmatizeInto(dst, tokens); err != nil {
				b.Fatal(err)
			}
		}
	})
	report(b, len(tokens))
}

func BenchmarkLanguagesParallel(b *testing.B) {
	lexicons := []*udlex.Lexicon{lexicon(b, "rus"), lexicon(b, "eng")}
	corpora := [][]string{
		benchTokens(),
		strings.Fields(strings.Repeat("cats mice unknown dogs cats mice birds unknown ", 40)),
	}
	var next atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		index := int(next.Add(1)-1) % len(lexicons)
		lex, tokens := lexicons[index], corpora[index]
		dst := make([]string, len(tokens))
		for pb.Next() {
			var err error
			if dst, err = lex.LemmatizeInto(dst, tokens); err != nil {
				b.Fatal(err)
			}
		}
	})
	report(b, len(corpora[0]))
}
