//go:build race

package udlex_test

// The race detector itself allocates, so allocation counts are skipped.
const raceDetector = true
