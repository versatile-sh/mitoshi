package conv

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const fileName = "ai-conversations.json"

// File is a Memory whose state survives restarts in one JSON file under a private directory.
type File struct {
	*Memory
	path string
}

// NewFile opens or creates the store in dir; the file is private to the server user.
func NewFile(dir string) (*File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("conv: %w", err)
	}
	f := &File{Memory: NewMemory(), path: filepath.Join(dir, fileName)}
	raw, err := os.ReadFile(f.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("conv: %w", err)
	default:
		var s snapshot
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("conv: %s is not a valid conversation file", f.path)
		}
		f.Memory.load(s)
	}
	f.Memory.persist = f.write
	return f, nil
}

func (f *File) write(s snapshot) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.path), fileName+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, f.path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
