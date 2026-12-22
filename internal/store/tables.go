package store

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

var createTable = regexp.MustCompile(`(?im)^\s*CREATE TABLE\s+(?:IF NOT EXISTS\s+)?([a-z_][a-z0-9_]*)`)

// Schema is what the migrations of this version make: Needed by every database, Optional for embeddings, and the tables of both without their partitions.
type Schema struct {
	Needed, Optional, Tables []string
}

// ReadSchema returns the schema of this version.
func ReadSchema() (Schema, error) {
	src, err := migrationSource()
	if err != nil {
		return Schema{}, err
	}
	var out Schema
	if out.Needed, err = pg.Versions(src); err != nil {
		return Schema{}, err
	}
	if out.Optional, err = VectorVersions(); err != nil {
		return Schema{}, err
	}
	out.Tables, err = tables()
	return out, err
}

func tables() ([]string, error) {
	out := []string{"schema_migrations"}
	for dir, files := range map[string]fs.FS{"migrations": migrationFS, "migrations_vector": vectorMigrationFS} {
		names, err := fs.Glob(files, dir+"/*.sql")
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			text, err := fs.ReadFile(files, name)
			if err != nil {
				return nil, err
			}
			for _, m := range createTable.FindAllStringSubmatch(string(text), -1) {
				if !strings.HasSuffix(m[1], "_default") {
					out = append(out, m[1])
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
