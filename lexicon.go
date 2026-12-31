package udlex

/*
#include "udlex.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"runtime"
	"strconv"
	"sync"
)

// ErrClosed reports a call on a closed [Lexicon].
var ErrClosed = errors.New("lexicon is closed")

// Option configures a [Lexicon] when it is loaded.
type Option func(*config)

type config struct {
	probes        Probes
	lowerChosen   bool
	spanCase      string
	spanMultiword string
	userBundle    string
	hasUserBundle bool
	useUser       bool
}

// WithUserDictionary adds your own word-to-lemma overrides from the user
// bundle at path. A missing or damaged bundle fails the load.
func WithUserDictionary(path string) Option {
	return func(c *config) {
		c.userBundle = path
		c.hasUserBundle = true
	}
}

// WithoutUserDictionary turns off lookups in the user bundle. The bundle is
// still checked and shown in [Meta], which helps when comparing answers.
func WithoutUserDictionary() Option { return func(c *config) { c.useUser = false } }

// WithProbes sets every probe at once.
//
// Deprecated: the zero Probes turns off all tables. Use
// [WithoutRules], [WithoutExternal], [WithEntities].
func WithProbes(probes Probes) Option {
	return func(c *config) { c.probes, c.lowerChosen = probes, true }
}

// WithoutRules returns unknown words unchanged instead of guessing their lemma.
func WithoutRules() Option { return func(c *config) { c.probes.UseRules = false } }

// WithoutExternal turns off the merged dictionary table and keeps the treebank tables.
func WithoutExternal() Option {
	return func(c *config) { c.probes.UseExternal, c.probes.UseExternalLower = false, false }
}

// WithEntities looks every token up in the entity table first. To do this for
// single tokens, set [Call].Entity or [Masks].Entities.
func WithEntities() Option { return func(c *config) { c.probes.UseEntities = true } }

// WithEntitiesLower turns on the entity table and also retries it with a
// lowercase key. Without this option, only span calls retry, and only if the
// dictionary asks for it.
func WithEntitiesLower() Option {
	return func(c *config) {
		c.probes.UseEntities, c.probes.UseEntitiesLower, c.lowerChosen = true, true, true
	}
}

// AlwaysProtected makes every call return its input unchanged. Flags of a
// single call cannot undo this.
func AlwaysProtected() Option { return func(c *config) { c.probes.Protected = true } }

// WithSpanCase overrides how the dictionary cases spans:
// [SpanCaseTransfer] or [SpanCaseVerbatim].
//
// Deprecated: meant only for evaluating dictionaries.
func WithSpanCase(policy string) Option { return func(c *config) { c.spanCase = policy } }

// WithSpanMultiword overrides how the dictionary answers multiword spans:
// [SpanMultiwordIdentity], [SpanMultiwordCompose] or [SpanMultiwordHead].
//
// Deprecated: meant only for evaluating dictionaries.
func WithSpanMultiword(policy string) Option {
	return func(c *config) { c.spanMultiword = policy }
}

// Values for [WithSpanCase] and [WithSpanMultiword].
const (
	SpanCaseTransfer      = "transfer" // copy the case of the input to the lemma
	SpanCaseVerbatim      = "verbatim" // return the stored lemma as is
	SpanMultiwordIdentity = "identity" // return an unknown span unchanged
	SpanMultiwordCompose  = "compose"  // lemmatize an unknown span word by word
	SpanMultiwordHead     = "head"     // lemmatize the head word and keep the rest
)

// Lexicon is an open dictionary for one language.
//
// It is immutable, and any number of goroutines may share it. Do not copy the
// struct. Keep the dictionary files unchanged until [Lexicon.Close].
type Lexicon struct {
	handle *lexiconHandle
	probes Probes
	meta   Meta
	pool   sync.Pool
}

// lexiconHandle is separate from [Lexicon] so that the cleanup of a lexicon
// that was never closed does not keep it reachable.
type lexiconHandle struct {
	ptr   *C.udlex_lexicon
	close func()
}

// Load opens one language of a bundle directory. The language is an ISO 639-3
// code such as "rus" or a [Language].Lexicon name.
//
//	lex, err := udlex.Load("bundle", "rus")
func Load(bundle, language string, options ...Option) (*Lexicon, error) {
	return open("load", options, func(c *config, probes *C.udlex_options, out **C.udlex_lexicon, cerr *C.udlex_bytes) C.int32_t {
		if c.hasUserBundle {
			return C.udlex_load_layered(
				stringPtr(bundle), C.size_t(len(bundle)),
				stringPtr(language), C.size_t(len(language)),
				stringPtr(c.userBundle), C.size_t(len(c.userBundle)), cFlag(c.useUser), probes,
				stringPtr(c.spanCase), C.size_t(len(c.spanCase)),
				stringPtr(c.spanMultiword), C.size_t(len(c.spanMultiword)),
				out, cerr)
		}
		return C.udlex_load(
			stringPtr(bundle), C.size_t(len(bundle)),
			stringPtr(language), C.size_t(len(language)),
			probes,
			stringPtr(c.spanCase), C.size_t(len(c.spanCase)),
			stringPtr(c.spanMultiword), C.size_t(len(c.spanMultiword)),
			out, cerr)
	})
}

// Open opens a dictionary directory without its bundle: either a language
// directory such as bundle/rus or one generation inside it.
func Open(path string, options ...Option) (*Lexicon, error) {
	return open("open", options, func(c *config, probes *C.udlex_options, out **C.udlex_lexicon, cerr *C.udlex_bytes) C.int32_t {
		if c.hasUserBundle {
			return C.udlex_open_layered(
				stringPtr(path), C.size_t(len(path)),
				stringPtr(c.userBundle), C.size_t(len(c.userBundle)), cFlag(c.useUser), probes,
				stringPtr(c.spanCase), C.size_t(len(c.spanCase)),
				stringPtr(c.spanMultiword), C.size_t(len(c.spanMultiword)),
				out, cerr)
		}
		return C.udlex_open(
			stringPtr(path), C.size_t(len(path)), probes,
			stringPtr(c.spanCase), C.size_t(len(c.spanCase)),
			stringPtr(c.spanMultiword), C.size_t(len(c.spanMultiword)),
			out, cerr)
	})
}

func open(
	op string, options []Option,
	call func(*config, *C.udlex_options, **C.udlex_lexicon, *C.udlex_bytes) C.int32_t,
) (*Lexicon, error) {
	settings := config{probes: DefaultProbes(), useUser: true}
	for _, option := range options {
		option(&settings)
	}
	probes := cOptions(settings.probes, settings.lowerChosen)
	var (
		ptr  *C.udlex_lexicon
		cerr C.udlex_bytes
	)
	if status := call(&settings, &probes, &ptr, &cerr); status != statusOK {
		return nil, fail(op, status, cerr)
	}

	handle := &lexiconHandle{ptr: ptr}
	handle.close = sync.OnceFunc(func() {
		C.udlex_close(handle.ptr)
		handle.ptr = nil
	})
	lexicon := &Lexicon{handle: handle, probes: settings.probes}
	runtime.AddCleanup(lexicon, func(h *lexiconHandle) { h.close() }, handle)

	meta, err := lexicon.readMeta()
	if err != nil {
		return nil, errors.Join(err, lexicon.Close())
	}
	lexicon.meta = meta
	return lexicon, nil
}

// Close frees the dictionary. Wait for all running calls first: closing during
// a call can crash the program. Closing twice is safe.
func (l *Lexicon) Close() error {
	l.handle.close()
	return nil
}

// Meta describes the dictionary: language, contents and measured accuracy.
func (l *Lexicon) Meta() Meta { return l.meta }

// Probes returns the tables this lexicon was loaded to use.
func (l *Lexicon) Probes() Probes { return l.probes }

// EnsureEntities returns an error only if the lexicon is closed: [Load] and
// [Open] already check the entity table.
func (l *Lexicon) EnsureEntities() error {
	_, err := l.pointer("ensure_entities")
	return err
}

// EntitiesReady reports whether the lexicon is open: [Load] and [Open] already
// read the entity table.
func (l *Lexicon) EntitiesReady() bool { return l.handle.ptr != nil }

func (l *Lexicon) readMeta() (Meta, error) {
	ptr, err := l.pointer("meta")
	if err != nil {
		return Meta{}, err
	}
	var out, cerr C.udlex_bytes
	status := C.udlex_meta_json(ptr, &out, &cerr)
	runtime.KeepAlive(l)
	if status != statusOK {
		return Meta{}, fail("meta", status, cerr)
	}
	var meta Meta
	if err := json.Unmarshal([]byte(take(out)), &meta); err != nil {
		return Meta{}, &Error{Op: "meta", Message: err.Error()}
	}
	return meta, nil
}

// pointer returns the engine handle, or [ErrClosed] under the caller's op.
func (l *Lexicon) pointer(op string) (*C.udlex_lexicon, error) {
	if l.handle.ptr == nil {
		return nil, &Error{Op: op, Code: CodeClosed, Err: ErrClosed}
	}
	return l.handle.ptr, nil
}

// one rejects a second options struct: a caller who passes two expects them to
// be merged.
func one[T any](op, what string, values []T) (T, error) {
	var zero T
	switch len(values) {
	case 0:
		return zero, nil
	case 1:
		return values[0], nil
	default:
		return zero, &Error{
			Op:      op,
			Code:    CodeArg,
			Message: "got " + strconv.Itoa(len(values)) + " " + what + " values, want at most one",
		}
	}
}

// Lemma returns the lemma of one token. A word that the dictionary neither
// knows nor can guess comes back unchanged.
//
//	lex.Lemma("mice")                                // mouse
//	lex.Lemma("Mice", udlex.Call{SentenceInitial: true})
//
// It fails if the token is not valid UTF-8 or the lexicon is closed. For
// running text, [Lexicon.Lemmatize] is faster: it makes one cgo call per
// sentence.
func (l *Lexicon) Lemma(token string, call ...Call) (string, error) {
	info, err := l.LemmaWithInfo(token, call...)
	return info.Lemma, err
}

// LemmaWithInfo returns the lemma and the stage that produced it. The stage
// tells an unknown word from a known word that is its own lemma.
func (l *Lexicon) LemmaWithInfo(token string, call ...Call) (Info, error) {
	options, err := one("lemma", "Call", call)
	if err != nil {
		return Info{}, err
	}
	ptr, err := l.pointer("lemma")
	if err != nil {
		return Info{}, err
	}
	buf := l.grab()
	defer l.pool.Put(buf)
	buf.out = grow(buf.out, len(token)+outputSlack)
	for range attempts {
		status := C.udlex_lemma(ptr, stringPtr(token), C.size_t(len(token)),
			C.uint8_t(options.flags()), bytePtr(buf.out), C.size_t(len(buf.out)),
			&buf.length, &buf.source, &buf.cerr)
		runtime.KeepAlive(l)
		if status != statusMoreSpace {
			return answer("lemma", token, status, buf)
		}
		buf.out = grow(buf.out, int(buf.length))
	}
	return Info{}, errShortBuffer("lemma")
}

// Knows reports whether any table holds the token. Guesses do not count.
// Comparing the lemma with the token is no substitute: a known word can be its
// own lemma.
func (l *Lexicon) Knows(token string, call ...Call) (bool, error) {
	options, err := one("knows", "Call", call)
	if err != nil {
		return false, err
	}
	ptr, err := l.pointer("knows")
	if err != nil {
		return false, err
	}
	buf := l.grab()
	defer l.pool.Put(buf)
	status := C.udlex_knows(ptr, stringPtr(token), C.size_t(len(token)),
		C.uint8_t(options.flags()), &buf.single, &buf.cerr)
	runtime.KeepAlive(l)
	if status != statusOK {
		return false, fail("knows", status, buf.cerr)
	}
	return buf.single != 0, nil
}
