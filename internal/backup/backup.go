// Package backup writes and restores a consistent copy of a team server: a pg_dump custom-format dump, the file blob directory and a manifest that records the schema.
package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// ManifestFormat is the manifest layout version this package writes and accepts.
	ManifestFormat = 1
	manifestName   = "manifest.json"
	dumpName       = "db.dump"
	blobsDir       = "blobs"
)

// Manifest describes one backup directory.
type Manifest struct {
	Format     int       `json:"format"`
	CreatedAt  time.Time `json:"created_at"`
	Binary     string    `json:"binary"`
	Schema     []string  `json:"schema"`
	Dump       string    `json:"dump"`
	DumpBytes  int64     `json:"dump_bytes"`
	DumpSHA256 string    `json:"dump_sha256"`
	Blobs      *Blobs    `json:"blobs,omitempty"`
}

// Blobs records the file blob directory copied next to the dump.
type Blobs struct {
	Dir   string `json:"dir"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// BackupOptions selects what Backup reads and where it writes.
type BackupOptions struct {
	DSN      string
	Out      string
	BlobsDir string
	Version  string
	Stdout   io.Writer
	Stderr   io.Writer
	Now      func() time.Time
}

// Backup dumps the database at opt.DSN into opt.Out, then copies opt.BlobsDir when set, and writes the manifest last. The dump role needs BYPASSRLS because every table forces row-level security.
func Backup(ctx context.Context, opt BackupOptions) (Manifest, error) {
	tg, err := parseTarget(opt.DSN)
	if err != nil {
		return Manifest{}, err
	}
	if err := os.MkdirAll(opt.Out, dirMode); err != nil {
		return Manifest{}, err
	}
	if _, err := os.Stat(filepath.Join(opt.Out, manifestName)); err == nil {
		return Manifest{}, fmt.Errorf("backup: %s already holds a backup; use a new directory", opt.Out)
	}
	dump := filepath.Join(opt.Out, dumpName)
	if err := run(ctx, tg, opt.Stderr, "pg_dump", "--format=custom", "--no-password", "--file="+dump, "--dbname="+tg.database); err != nil {
		_ = os.Remove(dump)
		return Manifest{}, explainRLS(err)
	}
	if err := os.Chmod(dump, fileMode); err != nil {
		return Manifest{}, err
	}
	sum, size, err := hashFile(dump)
	if err != nil {
		return Manifest{}, err
	}
	versions, err := dumpSchema(ctx, tg, dump)
	if err != nil {
		return Manifest{}, err
	}
	now := time.Now
	if opt.Now != nil {
		now = opt.Now
	}
	m := Manifest{Format: ManifestFormat, CreatedAt: now().UTC(), Binary: opt.Version, Schema: versions, Dump: dumpName, DumpBytes: size, DumpSHA256: sum}
	if opt.BlobsDir != "" {
		st, err := copyTree(opt.BlobsDir, filepath.Join(opt.Out, blobsDir))
		if err != nil {
			return Manifest{}, fmt.Errorf("backup: blobs: %w", err)
		}
		m.Blobs = &Blobs{Dir: blobsDir, Files: st.Files, Bytes: st.Bytes}
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	if err := os.WriteFile(filepath.Join(opt.Out, manifestName), append(raw, '\n'), fileMode); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func explainRLS(err error) error {
	if strings.Contains(err.Error(), "row-level security") {
		return fmt.Errorf("%w; every table forces row-level security, so the dump role needs BYPASSRLS (or superuser)", err)
	}
	return err
}

func run(ctx context.Context, tg target, stderr io.Writer, name string, args ...string) error {
	_, err := capture(ctx, tg, stderr, name, args...)
	return err
}

func capture(ctx context.Context, tg target, stderr io.Writer, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = tg.env
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("backup: %s not found in PATH; install the PostgreSQL client tools (version of the server or newer)", name)
		}
		return nil, fmt.Errorf("backup: %s: %v: %s", name, err, msg)
	}
	if stderr != nil && errBuf.Len() > 0 {
		_, _ = stderr.Write(errBuf.Bytes())
	}
	return out.Bytes(), nil
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func dumpSchema(ctx context.Context, tg target, dump string) ([]string, error) {
	out, err := capture(ctx, tg, nil, "pg_restore", "--data-only", "--table=schema_migrations", "--file=-", dump)
	if err != nil {
		return nil, err
	}
	versions := parseSchemaCopy(string(out))
	if len(versions) == 0 {
		return nil, errors.New("backup: the dump holds no schema_migrations rows; is this a Mitoshi database?")
	}
	return versions, nil
}

func parseSchemaCopy(text string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "COPY ") && strings.Contains(line, "schema_migrations"):
			in = true
		case in && line == `\.`:
			in = false
		case in && line != "":
			v, _, _ := strings.Cut(line, "\t")
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

func newerThan(dump, known []string) []string {
	var out []string
	for _, v := range dump {
		if !slices.Contains(known, v) {
			out = append(out, v)
		}
	}
	return out
}
