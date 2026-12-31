package udlex

/*
#include "udlex.h"
*/
import "C"

import (
	"math"
	"strconv"
	"unsafe"
)

// Taken from the header so that both sides agree.
const (
	flagSentenceInitial = uint8(C.UDLEX_SENTENCE_INITIAL)
	flagProtected       = uint8(C.UDLEX_PROTECTED)
	flagEntity          = uint8(C.UDLEX_ENTITY)
)

// Return codes that are not errors.
const (
	statusOK        = C.int32_t(C.UDLEX_OK)
	statusSame      = C.int32_t(C.UDLEX_SAME)
	statusMoreSpace = C.int32_t(C.UDLEX_MORE_SPACE)
)

// bytePtr returns nil for an empty slice. C may use Go memory only during the
// call, and udlex.h keeps no pointers.
func bytePtr(buffer []byte) *C.uint8_t {
	if len(buffer) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(&buffer[0]))
}

func offsetPtr(buffer []uint32) *C.uint32_t {
	if len(buffer) == 0 {
		return nil
	}
	return (*C.uint32_t)(unsafe.Pointer(&buffer[0]))
}

// stringPtr passes the string without a copy. An empty string becomes NULL,
// which the engine reads as "not set".
func stringPtr(text string) *C.uint8_t {
	if len(text) == 0 {
		return nil
	}
	return (*C.uint8_t)(unsafe.Pointer(unsafe.StringData(text)))
}

// take copies a buffer owned by the engine and frees it.
func take(owned C.udlex_bytes) string {
	if owned.ptr == nil || owned.len == 0 {
		return ""
	}
	text := C.GoStringN((*C.char)(unsafe.Pointer(owned.ptr)), C.int(owned.len))
	C.udlex_bytes_free(owned)
	return text
}

func fail(op string, code C.int32_t, owned C.udlex_bytes) error {
	return &Error{Op: op, Code: Code(code), Message: take(owned)}
}

// cOptions leaves the lowercase entity retry to the dictionary unless the
// caller chose it.
func cOptions(probes Probes, lowerChosen bool) C.udlex_options {
	lower := C.uint8_t(C.UDLEX_PROBE_DEFAULT)
	if lowerChosen {
		lower = cFlag(probes.UseEntitiesLower)
	}
	return C.udlex_options{
		use_entities:       cFlag(probes.UseEntities),
		use_entities_lower: lower,
		use_exact:          cFlag(probes.UseExact),
		use_lower:          cFlag(probes.UseLower),
		use_exact_lower:    cFlag(probes.UseExactLower),
		use_external:       cFlag(probes.UseExternal),
		use_external_lower: cFlag(probes.UseExternalLower),
		use_rules:          cFlag(probes.UseRules),
		protected_:         cFlag(probes.Protected),
	}
}

func cFlag(value bool) C.uint8_t {
	if value {
		return 1
	}
	return 0
}

const (
	// Lemmas are usually shorter than their tokens; this covers most that are not.
	outputSlack = 16
	// The second attempt uses the exact size that the engine returned.
	attempts = 2
)

// buffers is the reusable memory of one call.
type buffers struct {
	in      []byte   // tokens, joined
	offsets []uint32 // token bounds, len+1
	sepIn   []byte   // span separators, joined
	sepOff  []uint32 // separator bounds
	uposIn  []byte   // UPOS tags, joined
	uposOff []uint32 // tag bounds
	out     []byte   // changed lemmas, joined
	outOff  []uint32 // lemma bounds
	same    []byte   // 1: the lemma equals the token and is not in out
	sources []byte   // stage per token

	// C output parameters live here so that cgo does not move locals to the heap.
	length C.size_t
	single C.uint8_t
	source C.udlex_source
	cerr   C.udlex_bytes
}

func (l *Lexicon) grab() *buffers {
	if buf, ok := l.pool.Get().(*buffers); ok {
		return buf
	}
	return &buffers{}
}

// answer reads the result of a single call, except UDLEX_MORE_SPACE.
// UDLEX_SAME means that the answer is surface itself.
func answer(op, surface string, status C.int32_t, buf *buffers) (Info, error) {
	switch status {
	case statusSame:
	case statusOK:
		surface = string(buf.out[:buf.length])
	default:
		return Info{}, fail(op, status, buf.cerr)
	}
	source, err := decodeSource(op, uint8(buf.source))
	if err != nil {
		return Info{}, err
	}
	return Info{Lemma: surface, Source: source}, nil
}

// grow resizes the slice and reuses its capacity.
func grow[T any](buffer []T, need int) []T {
	if cap(buffer) >= need {
		return buffer[:need]
	}
	return make([]T, need)
}

// pack joins the strings and records their bounds.
func pack(data []byte, offsets []uint32, values []string) ([]byte, []uint32, bool) {
	data = data[:0]
	offsets = append(offsets[:0], 0)
	for _, value := range values {
		data = append(data, value...)
		if len(data) > math.MaxUint32 {
			return data, offsets, false
		}
		offsets = append(offsets, uint32(len(data)))
	}
	return data, offsets, true
}

func decodeSource(op string, code uint8) (Source, error) {
	source := Source(code)
	if source.IsValid() {
		return source, nil
	}
	return 0, &Error{
		Op:      op,
		Code:    CodeABI,
		Message: "engine returned unknown source code " + strconv.Itoa(int(code)),
	}
}

func errShortBuffer(op string) error {
	return &Error{Op: op, Code: CodeArg, Message: "output buffer still too small on the second attempt"}
}
