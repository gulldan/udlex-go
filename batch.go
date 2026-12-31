package udlex

/*
#include "udlex.h"
*/
import "C"

import (
	"runtime"
	"strconv"
)

// Lemmatize returns one lemma per token, in the same order.
//
//	lex.Lemmatize([]string{"mice", "were", "running"})  // [mouse be run]
//
// The first token counts as the start of a sentence; use [Masks] to mark other
// starts, protected tokens and entities. Each token is looked up by itself; see
// [Lexicon.LemmatizeContext] for ambiguous words.
func (l *Lexicon) Lemmatize(tokens []string, masks ...Masks) ([]string, error) {
	return l.LemmatizeInto(nil, tokens, masks...)
}

// LemmatizeInto is [Lexicon.Lemmatize] with the result stored in dst if it has
// the capacity. Without masks it then allocates only for lemmas that differ
// from their token. On error dst is unchanged.
func (l *Lexicon) LemmatizeInto(dst []string, tokens []string, masks ...Masks) ([]string, error) {
	return l.lemmatizeInto(dst, tokens, masks, nil)
}

// LemmatizeWithInfo is [Lexicon.Lemmatize] with the stage that produced each
// lemma.
func (l *Lexicon) LemmatizeWithInfo(tokens []string, masks ...Masks) ([]Info, error) {
	return l.lemmatizeWithInfo(tokens, masks, nil)
}

// LemmatizeContext is [Lexicon.Lemmatize] with hints for ambiguous words, used
// where the dictionary has learned them.
//
//	lex.Lemmatize([]string{"the", "left", "side"})                   // [the leave side]
//	lex.LemmatizeContext([]string{"the", "left", "side"}, nil, true) // [the left side]
//
// upos holds one Universal Dependencies part-of-speech tag per token; an empty
// tag gives no hint, and nil means no tags. If context is true, two
// words on each side also count, up to the sentence starts in [Masks].
func (l *Lexicon) LemmatizeContext(
	tokens, upos []string, context bool, masks ...Masks,
) ([]string, error) {
	if err := checkUPOS(tokens, upos); err != nil {
		return nil, err
	}
	lemmas, err := l.lemmatizeInto(make([]string, len(tokens)), tokens, masks, &sentence{upos, context})
	if err != nil {
		return nil, err
	}
	return lemmas, nil
}

// LemmatizeContextWithInfo is [Lexicon.LemmatizeContext] with the stage that
// produced each lemma. A lemma chosen by a hint has [SourceContext].
func (l *Lexicon) LemmatizeContextWithInfo(
	tokens, upos []string, context bool, masks ...Masks,
) ([]Info, error) {
	if err := checkUPOS(tokens, upos); err != nil {
		return nil, err
	}
	return l.lemmatizeWithInfo(tokens, masks, &sentence{upos, context})
}

// sentence holds the hints of LemmatizeContext.
type sentence struct {
	upos       []string
	neighbours bool
}

func checkUPOS(tokens, upos []string) error {
	if upos != nil && len(upos) != len(tokens) {
		return &Error{
			Op:   "lemmatize_context",
			Code: CodeArg,
			Message: "upos has " + strconv.Itoa(len(upos)) +
				" tags for " + strconv.Itoa(len(tokens)) + " tokens",
		}
	}
	return nil
}

func (l *Lexicon) lemmatizeInto(dst, tokens []string, masks []Masks, context *sentence) ([]string, error) {
	flags, err := packMasks(masks, len(tokens))
	if err != nil {
		return dst, err
	}
	result := grow(dst, len(tokens))
	if err := l.batch(result, nil, tokens, flags, context); err != nil {
		return dst, err
	}
	return result, nil
}

func (l *Lexicon) lemmatizeWithInfo(tokens []string, masks []Masks, context *sentence) ([]Info, error) {
	flags, err := packMasks(masks, len(tokens))
	if err != nil {
		return nil, err
	}
	infos := make([]Info, len(tokens))
	if err := l.batch(nil, infos, tokens, flags, context); err != nil {
		return nil, err
	}
	return infos, nil
}

// packMasks merges the masks into one flag byte per token. A mask of the wrong
// length is an error: cutting it would silently shift the marks.
func packMasks(masks []Masks, count int) ([]byte, error) {
	if len(masks) == 0 {
		return nil, nil // hot path: checking empty masks costs about 20 ns per call
	}
	mask, err := one("lemmatize", "Masks", masks)
	if err != nil {
		return nil, err
	}
	if err := mask.validate(count); err != nil {
		return nil, err
	}
	if mask.SentenceInitial == nil && mask.Protected == nil && mask.Entities == nil {
		return nil, nil
	}
	flags := make([]byte, count)
	for index := range flags {
		flags[index] = mask.flagsAt(index)
	}
	return flags, nil
}

func (m Masks) validate(count int) error {
	named := [...]struct {
		name   string
		values []bool
	}{
		{"SentenceInitial", m.SentenceInitial},
		{"Protected", m.Protected},
		{"Entities", m.Entities},
	}
	for _, mask := range named {
		if mask.values != nil && len(mask.values) != count {
			return &Error{
				Op:   "lemmatize",
				Code: CodeArg,
				Message: "mask " + mask.name + " has " +
					strconv.Itoa(len(mask.values)) + " values for " + strconv.Itoa(count) + " tokens",
			}
		}
	}
	return nil
}

func (m Masks) flagsAt(index int) uint8 {
	var flags uint8
	if (m.SentenceInitial == nil && index == 0) || (m.SentenceInitial != nil && m.SentenceInitial[index]) {
		flags |= flagSentenceInitial
	}
	if m.Protected != nil && m.Protected[index] {
		flags |= flagProtected
	}
	if m.Entities != nil && m.Entities[index] {
		flags |= flagEntity
	}
	return flags
}

// batch writes the answers to dst, infos or both. An empty batch never reaches
// the engine, so it succeeds even on a closed lexicon.
func (l *Lexicon) batch(dst []string, infos []Info, tokens []string, flags []byte, context *sentence) error {
	if len(tokens) == 0 {
		return nil
	}
	buf := l.grab()
	defer l.pool.Put(buf)
	if err := l.probeBatch(buf, tokens, flags, "lemmatize", infos != nil, context); err != nil {
		return err
	}
	start := uint32(0)
	for index, token := range tokens {
		end := buf.outOff[index+1]
		lemma := token
		if buf.same[index] == 0 {
			lemma = string(buf.out[start:end])
		}
		if dst != nil {
			dst[index] = lemma
		}
		if infos != nil {
			source, err := decodeSource("lemmatize", buf.sources[index])
			if err != nil {
				return err
			}
			infos[index] = Info{Lemma: lemma, Source: source}
		}
		start = end
	}
	return nil
}

// probeBatch runs the batch and leaves the answers in buf.
func (l *Lexicon) probeBatch(
	buf *buffers, tokens []string, flags []byte, op string, wantSources bool, context *sentence,
) error {
	ptr, err := l.pointer(op)
	if err != nil {
		return err
	}
	var ok bool
	if buf.in, buf.offsets, ok = pack(buf.in, buf.offsets, tokens); !ok {
		return &Error{Op: op, Code: CodeArg, Message: "tokens exceed 4 GiB"}
	}
	buf.outOff = grow(buf.outOff, len(tokens)+1)
	buf.same = grow(buf.same, len(tokens))
	if wantSources {
		buf.sources = grow(buf.sources, len(tokens))
	} else {
		buf.sources = buf.sources[:0]
	}
	buf.out = grow(buf.out, len(buf.in)+outputSlack)
	var upos *C.uint32_t
	buf.uposIn = buf.uposIn[:0]
	if context != nil && context.upos != nil {
		if buf.uposIn, buf.uposOff, ok = pack(buf.uposIn, buf.uposOff, context.upos); !ok {
			return &Error{Op: op, Code: CodeArg, Message: "upos tags exceed 4 GiB"}
		}
		upos = offsetPtr(buf.uposOff)
	}

	for range attempts {
		var status C.int32_t
		if context == nil || (context.upos == nil && !context.neighbours) {
			status = C.udlex_lemmatize(ptr,
				bytePtr(buf.in), C.size_t(len(buf.in)),
				offsetPtr(buf.offsets), C.size_t(len(tokens)),
				bytePtr(flags),
				bytePtr(buf.out), C.size_t(len(buf.out)),
				offsetPtr(buf.outOff), bytePtr(buf.same), bytePtr(buf.sources),
				&buf.length, &buf.cerr)
		} else {
			status = C.udlex_lemmatize_context(ptr,
				bytePtr(buf.in), C.size_t(len(buf.in)),
				offsetPtr(buf.offsets), C.size_t(len(tokens)),
				bytePtr(flags),
				bytePtr(buf.uposIn), C.size_t(len(buf.uposIn)), upos,
				cFlag(context.neighbours),
				bytePtr(buf.out), C.size_t(len(buf.out)),
				offsetPtr(buf.outOff), bytePtr(buf.same), bytePtr(buf.sources),
				&buf.length, &buf.cerr)
		}
		runtime.KeepAlive(l)
		switch status {
		case statusOK:
			return nil
		case statusMoreSpace:
			buf.out = grow(buf.out, int(buf.length))
		default:
			return fail(op, status, buf.cerr)
		}
	}
	return errShortBuffer(op)
}

// AppendLemmatized appends the lemmatized text to dst and returns the extended
// slice, like append. Without masks and with enough capacity in dst it does not
// allocate.
//
//	out, err = lex.AppendLemmatized(out[:0], tokens, gaps)
//
// gaps holds the text before the first token, between tokens and after the
// last, so it has one element more than tokens. The result then differs from
// the original text only in the lemmas. With nil gaps, lemmas are joined by one
// space.
func (l *Lexicon) AppendLemmatized(
	dst []byte, tokens []string, gaps []string, masks ...Masks,
) ([]byte, error) {
	flags, err := packMasks(masks, len(tokens))
	if err != nil {
		return dst, err
	}
	if gaps != nil && len(gaps) != len(tokens)+1 {
		return dst, &Error{
			Op:   "append_lemmatized",
			Code: CodeArg,
			Message: "gaps has " + strconv.Itoa(len(gaps)) + " elements, want " +
				strconv.Itoa(len(tokens)+1) + ": before, between and after the tokens",
		}
	}
	if len(tokens) == 0 {
		if len(gaps) == 1 {
			dst = append(dst, gaps[0]...)
		}
		return dst, nil
	}
	buf := l.grab()
	defer l.pool.Put(buf)
	if err := l.probeBatch(buf, tokens, flags, "append_lemmatized", false, nil); err != nil {
		return dst, err
	}

	start := uint32(0)
	for index, token := range tokens {
		switch {
		case gaps != nil:
			dst = append(dst, gaps[index]...)
		case index > 0:
			dst = append(dst, ' ')
		}
		end := buf.outOff[index+1]
		if buf.same[index] != 0 {
			dst = append(dst, token...)
		} else {
			dst = append(dst, buf.out[start:end]...)
		}
		start = end
	}
	if gaps != nil {
		dst = append(dst, gaps[len(tokens)]...)
	}
	return dst, nil
}
