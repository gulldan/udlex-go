package udlex

import (
	"errors"
	"testing"
)

// Every C ABI code decodes; an unknown one is an ABI error, not an answer.
func TestDecodeSource(t *testing.T) {
	for code := range uint8(SourceContext) + 1 {
		if source, err := decodeSource("test", code); err != nil || source != Source(code) {
			t.Fatalf("code %d: %v, %v", code, source, err)
		}
	}
	for _, code := range []uint8{uint8(SourceContext) + 1, 127, 255} {
		var failure *Error
		if _, err := decodeSource("test", code); !errors.As(err, &failure) || failure.Code != CodeABI {
			t.Fatalf("code %d: got %v, want CodeABI", code, err)
		}
	}
}
