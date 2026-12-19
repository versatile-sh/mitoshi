// Package atomicfile holds the durability steps shared by every temp-and-rename writer.
package atomicfile

import "os"

// SyncDir flushes a directory entry so a completed rename survives a crash; best effort where unsupported.
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	if err := d.Sync(); err != nil && !os.IsPermission(err) {
		return err
	}
	return nil
}
