package udlex

/*
#include "udlex.h"
*/
import "C"

import (
	"runtime"
	"strconv"
)

const (
	opLemmaSpan     = "lemma_span"
	opLemmaSpanText = "lemma_span_text"
)

// LemmaSpanText returns the canonical form of a named entity given as text.
//
// Use it for mentions that your own entity recognizer found. A stored name
// answers for the whole mention. Otherwise a single word is lemmatized as usual,
// and a mention of several words comes back unchanged with all its whitespace.
// The published dictionaries store few names of several words.
//
// Empty text and text with leading or trailing whitespace fail with
// [CodeSurface]. Leave [Span].Separators nil here.
func (l *Lexicon) LemmaSpanText(text string, span ...Span) (string, error) {
	info, err := l.LemmaSpanTextWithInfo(text, span...)
	return info.Lemma, err
}

// LemmaSpanTextWithInfo is [Lexicon.LemmaSpanText] with the stage that produced
// the answer.
func (l *Lexicon) LemmaSpanTextWithInfo(text string, span ...Span) (Info, error) {
	options, err := one(opLemmaSpanText, "Span", span)
	if err != nil {
		return Info{}, err
	}
	if options.Separators != nil {
		return Info{}, &Error{
			Op:      opLemmaSpanText,
			Code:    CodeArg,
			Message: "Separators must be nil: the text already contains them",
		}
	}
	ptr, err := l.pointer(opLemmaSpanText)
	if err != nil {
		return Info{}, err
	}
	buf := l.grab()
	defer l.pool.Put(buf)
	buf.out = grow(buf.out, len(text)+outputSlack)
	for range attempts {
		status := C.udlex_lemma_span_text(ptr, stringPtr(text), C.size_t(len(text)),
			C.uint8_t(options.flags()), bytePtr(buf.out), C.size_t(len(buf.out)),
			&buf.length, &buf.source, &buf.cerr)
		runtime.KeepAlive(l)
		if status != statusMoreSpace {
			return answer(opLemmaSpanText, text, status, buf)
		}
		buf.out = grow(buf.out, int(buf.length))
	}
	return Info{}, errShortBuffer(opLemmaSpanText)
}

// LemmaSpan is [Lexicon.LemmaSpanText] for the tokens in [start, end).
//
//	lex.LemmaSpan([]string{"moved", "to", "New", "York"}, 2, 4)
//
// The tokens are joined by [Span].Separators, which must have end-start-1
// elements, or by single spaces if it is nil. An empty or out-of-range interval
// and a wrong number of separators fail with [CodeArg].
func (l *Lexicon) LemmaSpan(tokens []string, start, end int, span ...Span) (string, error) {
	info, err := l.LemmaSpanWithInfo(tokens, start, end, span...)
	return info.Lemma, err
}

// LemmaSpanWithInfo is [Lexicon.LemmaSpan] with the stage that produced the
// answer.
func (l *Lexicon) LemmaSpanWithInfo(tokens []string, start, end int, span ...Span) (Info, error) {
	options, err := one(opLemmaSpan, "Span", span)
	if err != nil {
		return Info{}, err
	}
	parts, err := spanParts(tokens, start, end, options)
	if err != nil {
		return Info{}, err
	}
	ptr, err := l.pointer(opLemmaSpan)
	if err != nil {
		return Info{}, err
	}
	buf := l.grab()
	defer l.pool.Put(buf)

	var ok bool
	if buf.in, buf.offsets, ok = pack(buf.in, buf.offsets, parts); !ok {
		return Info{}, &Error{Op: opLemmaSpan, Code: CodeArg, Message: "span exceeds 4 GiB"}
	}
	hasSeparators := C.uint8_t(0)
	if options.Separators != nil {
		hasSeparators = 1
		if buf.sepIn, buf.sepOff, ok = pack(buf.sepIn, buf.sepOff, options.Separators); !ok {
			return Info{}, &Error{Op: opLemmaSpan, Code: CodeArg, Message: "separators exceed 4 GiB"}
		}
	}
	buf.out = grow(buf.out, len(buf.in)+len(buf.sepIn)+outputSlack)
	for range attempts {
		status := C.udlex_lemma_span(ptr,
			bytePtr(buf.in), C.size_t(len(buf.in)),
			offsetPtr(buf.offsets), C.size_t(len(parts)),
			bytePtr(buf.sepIn), C.size_t(len(buf.sepIn)),
			offsetPtr(buf.sepOff), C.size_t(len(options.Separators)),
			hasSeparators, C.uint8_t(options.flags()),
			bytePtr(buf.out), C.size_t(len(buf.out)),
			&buf.length, &buf.source, &buf.cerr)
		runtime.KeepAlive(l)
		if status == statusSame {
			// The engine joins the surface itself, so SAME breaks the protocol.
			return Info{}, fail(opLemmaSpan, status, buf.cerr)
		}
		if status != statusMoreSpace {
			return answer(opLemmaSpan, "", status, buf)
		}
		buf.out = grow(buf.out, int(buf.length))
	}
	return Info{}, errShortBuffer(opLemmaSpan)
}

// spanParts checks the interval and the separators and returns the span's tokens.
func spanParts(tokens []string, start, end int, span Span) ([]string, error) {
	if start < 0 || end > len(tokens) || start >= end {
		return nil, &Error{
			Op:   opLemmaSpan,
			Code: CodeArg,
			Message: "span [" + strconv.Itoa(start) + ", " + strconv.Itoa(end) +
				") is empty or outside " + strconv.Itoa(len(tokens)) + " tokens",
		}
	}
	parts := tokens[start:end]
	if span.Separators != nil && len(span.Separators) != len(parts)-1 {
		return nil, &Error{
			Op:   opLemmaSpan,
			Code: CodeArg,
			Message: "Separators has " + strconv.Itoa(len(span.Separators)) +
				" elements, want " + strconv.Itoa(len(parts)-1),
		}
	}
	return parts, nil
}
