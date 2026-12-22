// Package bounded reads JSON and XML documents of unknown origin piece by piece, so a small file never grows into a large value in memory.
package bounded

import "errors"

var (
	// ErrTooLarge reports a document over a limit.
	ErrTooLarge = errors.New("bounded: document too large")
	// ErrShape reports a field whose type is not the one its reader asked for.
	ErrShape = errors.New("bounded: a field has an unexpected type")
)
