// Package udlex turns tokens into their dictionary forms: "mice were running"
// becomes "mouse be run".
//
// Open a dictionary with [Load], share the [Lexicon] across goroutines and close
// it after all readers finish. Dictionaries are separate downloads, see
// https://github.com/gulldan/udlex-go#install. The Rust engine is linked
// statically through cgo.
package udlex
