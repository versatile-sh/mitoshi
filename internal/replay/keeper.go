package replay

import (
	"bufio"
	"errors"
	"fmt"
	"os"
)

var errKeeper = errors.New("replay: the private file failed")

type span struct {
	at   int64
	size int
}

type keeper struct {
	f       *os.File
	w       *bufio.Writer
	size    int64
	removed bool
}

func newKeeper(dir string) (*keeper, error) {
	f, err := os.CreateTemp(dir, "mitoshi-replay-*")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errKeeper, err)
	}
	return &keeper{f: f, w: bufio.NewWriterSize(f, 256<<10), removed: os.Remove(f.Name()) == nil}, nil
}

func (k *keeper) put(raw []byte) (span, error) {
	s := span{at: k.size, size: len(raw)}
	n, err := k.w.Write(raw)
	k.size += int64(n)
	if err != nil {
		return span{}, fmt.Errorf("%w: %w", errKeeper, err)
	}
	return s, nil
}

func (k *keeper) flush() error {
	if err := k.w.Flush(); err != nil {
		return fmt.Errorf("%w: %w", errKeeper, err)
	}
	return nil
}

func (k *keeper) get(s span) ([]byte, error) {
	raw := make([]byte, s.size)
	if s.size == 0 {
		return raw, nil
	}
	if _, err := k.f.ReadAt(raw, s.at); err != nil {
		return nil, fmt.Errorf("%w: %w", errKeeper, err)
	}
	return raw, nil
}

func (k *keeper) close() {
	_ = k.f.Close()
	if !k.removed {
		_ = os.Remove(k.f.Name())
	}
}
