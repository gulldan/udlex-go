package udlex

import (
	"fmt"
	"strconv"
)

// Source is the stage that produced a lemma. Its values and [Source.String]
// names are stable and match the source field of the Python package.
type Source uint8

// Stages, in the order of their C ABI codes.
const (
	SourceEntity        Source = iota // entity table
	SourceEntityLower                 // entity table, lowercase key
	SourceExact                       // treebank vocabulary, exact form
	SourceLower                       // treebank vocabulary, lowercase table
	SourceExactLower                  // treebank vocabulary, exact table with a lowercase key
	SourceExternal                    // merged dictionary table
	SourceExternalLower               // merged dictionary table, lowercase key
	SourceRule                        // guess for an unknown word
	SourceIdentity                    // nothing matched; the input is returned
	SourceProtected                   // the caller asked to keep the input
	SourceComposed                    // span lemmatized word by word
	SourcePhrase                      // span rewritten by a pattern
	SourceUser                        // user dictionary
	SourceUserLower                   // user dictionary, lowercase key
	SourceContext                     // treebank vocabulary, chosen by a neighbour or a UPOS tag
)

//nolint:gochecknoglobals // names by Source code
var sourceNames = [...]string{
	"entity", "entity_lower", "exact", "lower", "exact_lower", "external",
	"external_lower", "rule", "identity", "protected", "composed", "phrase",
	"user", "user_lower", "context",
}

// String returns the stable name of the stage, for logs and statistics.
func (s Source) String() string {
	if s.IsValid() {
		return sourceNames[s]
	}
	return "source(" + strconv.Itoa(int(s)) + ")"
}

// IsValid reports whether this version knows the value. Methods of this package
// return only valid values; check a Source that you read from elsewhere.
func (s Source) IsValid() bool { return s <= SourceContext }

// IsKnown reports whether the lemma is a stored dictionary entry and not a
// guess, a composed span or the input itself.
func (s Source) IsKnown() bool {
	switch s {
	case SourceEntity, SourceEntityLower, SourceExact, SourceLower,
		SourceExactLower, SourceExternal, SourceExternalLower, SourceUser,
		SourceUserLower, SourceContext:
		return true
	default:
		return false
	}
}

// IsLemmatized reports whether any stage answered. It is false only for
// [SourceIdentity], [SourceProtected] and invalid values. A lemma can equal its
// token and still be lemmatized.
func (s Source) IsLemmatized() bool {
	return s.IsValid() && s != SourceIdentity && s != SourceProtected
}

// Info is a lemma and the stage that produced it.
type Info struct {
	Lemma  string
	Source Source
}

// Call holds the options of a single-token call. The zero value is an ordinary
// token inside a sentence.
type Call struct {
	// SentenceInitial marks the first token of a sentence. It matters only for
	// a capitalized token: a common word or a name.
	SentenceInitial bool
	// Protected returns the token unchanged without a lookup.
	Protected bool
	// Entity looks only in the entity table and otherwise returns the token
	// unchanged. For whole mentions use [Lexicon.LemmaSpanText].
	Entity bool
}

func (c Call) flags() uint8 {
	return flagIf(c.SentenceInitial, flagSentenceInitial) | flagIf(c.Protected, flagProtected) |
		flagIf(c.Entity, flagEntity)
}

// Span holds the options of a span call.
type Span struct {
	// Separators is the original text between the tokens of the span, one
	// element fewer than tokens. If nil, tokens are joined by single spaces.
	Separators []string
	// SentenceInitial marks a span that starts a sentence. It matters only for
	// spans of one word.
	SentenceInitial bool
	// Protected returns the joined span unchanged without a lookup.
	Protected bool
}

func (s Span) flags() uint8 {
	return flagIf(s.SentenceInitial, flagSentenceInitial) | flagIf(s.Protected, flagProtected)
}

func flagIf(set bool, flag uint8) uint8 {
	if set {
		return flag
	}
	return 0
}

// Masks marks tokens of a batch. Each mask is nil or has one value per token.
// With a nil SentenceInitial, only the first token starts a sentence.
type Masks struct {
	SentenceInitial []bool
	Protected       []bool
	Entities        []bool
}

// Probes lists the tables a lexicon may use; it is fixed at load time. The zero
// value turns everything off. The default is [DefaultProbes].
type Probes struct {
	UseEntities      bool
	UseEntitiesLower bool
	UseExact         bool
	UseLower         bool
	UseExactLower    bool
	UseExternal      bool
	UseExternalLower bool
	UseRules         bool
	Protected        bool
}

// DefaultProbes turns on the treebank tables, the merged dictionary and guesses.
// The entity table answers only when a call asks for it.
func DefaultProbes() Probes {
	return Probes{
		UseExact:         true,
		UseLower:         true,
		UseExactLower:    true,
		UseExternal:      true,
		UseExternalLower: true,
		UseRules:         true,
	}
}

// Language is one dictionary of a bundle. Read Accuracy together with Baseline;
// [Language.Gain] returns the difference.
type Language struct {
	ISO6393        string   `json:"iso639_3"`        // ISO 639-3 code to pass to [Load]
	Name           string   `json:"name"`            // English name
	Lexicon        string   `json:"lexicon"`         // directory in the bundle; also accepted by [Load]
	Variant        string   `json:"variant"`         // full, lookup, rules, corpus, identity
	TrainingTokens uint64   `json:"training_tokens"` // annotated tokens it learned from
	Entries        uint64   `json:"entries"`         // stored word-to-lemma rows
	Accuracy       *float64 `json:"accuracy"`        // exact lemma match on test data; nil if not measured
	Baseline       *float64 `json:"baseline"`        // accuracy of returning every token unchanged
	IsUseful       *bool    `json:"is_useful"`       // whether it beats the baseline
	// Scores on the data that chose the variant (dev or train-cv). They are the
	// only scores in dictionaries without a test measurement.
	SelectedOn        *string  `json:"selected_on"`
	SelectionAccuracy *float64 `json:"selection_accuracy"`
	SelectionBaseline *float64 `json:"selection_baseline"`
}

// Gain returns Accuracy minus Baseline, or false if either was not measured.
func (l Language) Gain() (float64, bool) {
	if l.Accuracy == nil || l.Baseline == nil {
		return 0, false
	}
	return *l.Accuracy - *l.Baseline, true
}

// Meta describes an open dictionary.
type Meta struct {
	Name           string   `json:"name"`        // lexicon name, usually the language code or a treebank
	Language       string   `json:"language"`    // English name of the language
	ISO6393        string   `json:"iso639_3"`    // ISO 639-3 code
	Source         string   `json:"source"`      // data it learned from
	Variant        string   `json:"variant"`     // full, lookup, rules, corpus, identity
	SelectedOn     *string  `json:"selected_on"` // data that chose the variant: dev or train-cv
	TrainingTokens uint64   `json:"training_tokens"`
	Entries        uint64   `json:"entries"`
	Accuracy       *float64 `json:"accuracy"`
	Baseline       *float64 `json:"baseline"`
	IsUseful       *bool    `json:"is_useful"`
	// With a non-empty user dictionary the three fields above are nil, because
	// the answers are no longer the measured ones. The Base fields keep the
	// scores of the dictionary itself.
	BaseAccuracy      *float64 `json:"base_accuracy"`
	BaseBaseline      *float64 `json:"base_baseline"`
	BaseIsUseful      *bool    `json:"base_is_useful"`
	HasUserDictionary bool     `json:"has_user_dictionary"`
	UserEntries       uint64   `json:"user_entries"`
	UserGeneration    *string  `json:"user_generation"`
	Generation        *string  `json:"generation"`     // immutable version of the files on disk
	FormatVersion     uint32   `json:"format_version"` // on-disk format
	Normalization     string   `json:"normalization"`  // Unicode normalization of keys and lemmas
	SpanCase          *string  `json:"span_case"`      // how the dictionary cases spans; nil if not set
	SpanMultiword     *string  `json:"span_multiword"` // how it answers multiword spans; nil if not set
	// Span rules in effect. They differ from the dictionary's only after
	// [WithSpanCase] or [WithSpanMultiword].
	EffectiveSpanCase      string `json:"effective_span_case"`
	EffectiveSpanMultiword string `json:"effective_span_multiword"`
	// Whether span calls retry the entity table with a lowercase key: as the
	// dictionary asks, and as in effect after [WithEntitiesLower].
	EntityLower            bool `json:"entity_lower"`
	EffectiveEntitiesLower bool `json:"effective_entities_lower"`
}

// Code says what failed.
type Code int32

// Error codes.
const (
	CodeArg      Code = -1 // invalid argument
	CodeUTF8     Code = -2 // input is not UTF-8
	CodeOpen     Code = -3 // the dictionary is missing, damaged or in an unsupported format
	CodeSurface  Code = -4 // the span is empty or has leading or trailing whitespace
	CodeEntities Code = -5 // no longer returned: [Load] reports a damaged entity table as CodeOpen
	CodePanic    Code = -6 // internal engine error
	CodeClosed   Code = -7 // the lexicon is closed; wraps [ErrClosed]
	CodeABI      Code = -8 // the engine returned an unknown value
)

func (c Code) String() string {
	switch c {
	case CodeArg:
		return "invalid argument"
	case CodeUTF8:
		return "invalid UTF-8"
	case CodeOpen:
		return "cannot open the dictionary"
	case CodeSurface:
		return "invalid span"
	case CodeEntities:
		return "damaged entity table"
	case CodePanic:
		return "engine panic"
	case CodeClosed:
		return "lexicon is closed"
	case CodeABI:
		return "ABI mismatch"
	default:
		return "code " + strconv.Itoa(int(c))
	}
}

// Error is the type of every error in this package:
//
//	var failure *udlex.Error
//	if errors.As(err, &failure) && failure.Code == udlex.CodeSurface { … }
//
// A closed lexicon also matches errors.Is(err, udlex.ErrClosed).
type Error struct {
	Op      string // the call that failed
	Code    Code   // what failed
	Message string // details, with paths where they matter
	Err     error  // [ErrClosed] or nil
}

func (e *Error) Error() string {
	switch {
	case e.Message != "":
		return fmt.Sprintf("udlex: %s: %s", e.Op, e.Message)
	case e.Err != nil:
		return fmt.Sprintf("udlex: %s: %s", e.Op, e.Err)
	default:
		return fmt.Sprintf("udlex: %s: %s", e.Op, e.Code)
	}
}

// Unwrap returns Err for [errors.Is].
func (e *Error) Unwrap() error { return e.Err }
