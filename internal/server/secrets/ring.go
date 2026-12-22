package secrets

import (
	"crypto/rand"
	"slices"
	"strings"
	"sync"
	"time"
)

// MinKey is the length in bytes below which a key is refused.
const MinKey = 32

// Ring is a set of keys: the first one signs and seals, and every one verifies and opens.
type Ring struct {
	main *Value
	old  [][]byte

	mu   sync.Mutex
	text string
	keys [][]byte
}

// NewRing holds the keys of main, one in a line, and then previous.
// A text that has a line below MinKey is one key, and a text of several keys still verifies as the one key it was before.
func NewRing(main *Value, previous ...string) *Ring {
	r := &Ring{main: main}
	for _, p := range previous {
		r.old = append(r.old, []byte(p))
	}
	return r
}

// FixedRing is a ring of one key that never changes.
func FixedRing(key []byte) *Ring { return NewRing(Fixed(string(key))) }

// Every sets the shortest time between two looks at the file of the keys.
func (r *Ring) Every(d time.Duration) {
	if r != nil {
		r.main.Every(d)
	}
}

// OnError sets who hears that the changed file of the keys could not be used.
func (r *Ring) OnError(fn func(error)) {
	if r != nil {
		r.main.OnError(fn)
	}
}

// Keys are the keys in order, the one that signs first; a ring without a key makes one that dies with the process.
func (r *Ring) Keys() [][]byte {
	if r == nil {
		return [][]byte{processKey()}
	}
	text := r.main.Get()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keys == nil || text != r.text {
		r.text, r.keys = text, slices.Concat(split(text), r.old)
		if len(r.keys) == 0 {
			r.keys = [][]byte{processKey()}
		}
	}
	return r.keys
}

func split(text string) [][]byte {
	if text == "" {
		return nil
	}
	var out [][]byte
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) < MinKey {
			return [][]byte{[]byte(text)}
		}
		out = append(out, []byte(line))
	}
	if len(out) == 1 && string(out[0]) == text {
		return out
	}
	return append(out, []byte(text))
}

var processKey = sync.OnceValue(func() []byte {
	key := make([]byte, MinKey)
	_, _ = rand.Read(key)
	return key
})
