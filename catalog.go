package udlex

/*
#include "udlex.h"
*/
import "C"

import (
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// BundleVariable is the environment variable that names the bundle directory.
const BundleVariable = "UDLEX_BUNDLE"

// DefaultBundle is the bundle directory used when [BundleVariable] is not set.
const DefaultBundle = "bundle"

// BundlePath returns the directory with the installed dictionaries.
func BundlePath() string {
	return cmp.Or(os.Getenv(BundleVariable), DefaultBundle)
}

// LoadInstalled is [Load] from [BundlePath]. If the language is missing, the
// error names the directory, the installed languages and a likely match.
func LoadInstalled(language string, options ...Option) (*Lexicon, error) {
	bundle := BundlePath()
	lexicon, err := Load(bundle, language, options...)
	if err != nil {
		return nil, explainMissing(bundle, language, err)
	}
	return lexicon, nil
}

// explainMissing adds to an open error what the caller needs to fix it.
func explainMissing(bundle, language string, err error) error {
	var failure *Error
	if !errors.As(err, &failure) || failure.Code != CodeOpen {
		return err
	}
	where, _ := filepath.Abs(bundle)
	origin := BundleVariable + " is not set"
	if configured := os.Getenv(BundleVariable); configured != "" {
		origin = BundleVariable + "=" + configured
	}
	listed, listErr := Languages(bundle)
	if listErr != nil || len(listed) == 0 {
		failure.Message = "no usable dictionaries in " + where + " (" + origin + "): " + failure.Message +
			"; unpack a dictionary archive so that " + filepath.Join(where, language) +
			" exists, or set " + BundleVariable
		return failure
	}
	codes := make([]string, 0, len(listed))
	for _, entry := range listed {
		if language == entry.ISO6393 || language == entry.Lexicon {
			return err // installed but unreadable: the engine names the cause
		}
		codes = append(codes, entry.ISO6393)
	}
	hint := ""
	if meant := suggest(language, listed); meant != "" && meant != language {
		hint = " (did you mean " + meant + "?)"
	}
	failure.Message = "no dictionary for " + language + hint + " in " + where + " (" + origin +
		"); installed: " + strings.Join(codes, ", ")
	return failure
}

// suggest returns the only listed language that name can mean: a code, a lexicon
// name or its prefix (ru in ru_taiga), or an English name.
func suggest(name string, listed []Language) string {
	key := strings.ToLower(name)
	found := ""
	for _, entry := range listed {
		prefix, _, _ := strings.Cut(entry.Lexicon, "_")
		if key != entry.ISO6393 && key != entry.Lexicon && key != strings.ToLower(entry.Name) && key != prefix {
			continue
		}
		if found != "" && found != entry.ISO6393 {
			return ""
		}
		found = entry.ISO6393
	}
	return found
}

// Languages lists the dictionaries of a bundle. It reads only their metadata.
func Languages(bundle string) ([]Language, error) {
	var out, cerr C.udlex_bytes
	status := C.udlex_languages_json(stringPtr(bundle), C.size_t(len(bundle)), &out, &cerr)
	runtime.KeepAlive(bundle)
	if status != statusOK {
		return nil, fail("languages", status, cerr)
	}
	var languages []Language
	if err := json.Unmarshal([]byte(take(out)), &languages); err != nil {
		return nil, &Error{Op: "languages", Message: err.Error()}
	}
	return languages, nil
}

// SupportedLanguages is [Languages] for [BundlePath].
func SupportedLanguages() ([]Language, error) { return Languages(BundlePath()) }

// Format describes the on-disk dictionary format of this build. The engine
// writes one version and reads a range; see [FormatRemedy].
type Format struct {
	Version          string   `json:"version"`            // engine version
	FormatVersion    uint32   `json:"format_version"`     // version that this build writes
	MinFormatVersion uint32   `json:"min_format_version"` // oldest version that it reads
	FormatRange      string   `json:"format_range"`       // versions that it reads, such as "4-6"
	MinCoreRelease   string   `json:"min_core_release"`   // oldest engine that reads FormatVersion
	EntityEncoding   string   `json:"entity_encoding"`    // key encoding of the entity table
	Normalization    string   `json:"normalization"`      // Unicode normalization of keys and lemmas
	PhraseCodec      string   `json:"phrase_codec"`       // encoding of span patterns
	PhraseSeparator  string   `json:"phrase_separator"`   // field separator in pattern keys
	PhraseTail       int      `json:"phrase_tail"`        // trailing characters of a token in pattern keys
	Sources          []string `json:"sources"`            // source files of a dictionary
}

//nolint:gochecknoglobals // parsed once, on demand
var constants = sync.OnceValue(readConstants)

func readConstants() Format {
	var out, cerr C.udlex_bytes
	if status := C.udlex_constants_json(&out, &cerr); status != statusOK {
		C.udlex_bytes_free(cerr)
		return Format{}
	}
	var format Format
	if err := json.Unmarshal([]byte(take(out)), &format); err != nil {
		return Format{}
	}
	return format
}

// Constants returns the format constants of this build.
func Constants() Format { return constants() }

// Version returns the version of the linked engine, which is also the version of
// this module.
func Version() string { return constants().Version }

// FormatSupported reports whether this build reads dictionaries of the format.
func FormatSupported(formatVersion uint32) bool {
	return C.udlex_format_supported(C.uint32_t(formatVersion)) != 0
}

// FormatRemedy says what to do about a format that this build does not read:
// upgrade the module or rebuild the dictionary.
func FormatRemedy(formatVersion uint32) (string, error) {
	var out, cerr C.udlex_bytes
	if status := C.udlex_format_remedy(C.uint32_t(formatVersion), &out, &cerr); status != statusOK {
		return "", fail("format_remedy", status, cerr)
	}
	return take(out), nil
}
