package pg

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestMigrationVersionsTolerateGapsAndMixNoTxFiles(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{
		"0017_log_index.sql":             {Data: []byte("SELECT 1;")},
		"0019_chunk_embeddings.notx.sql": {Data: []byte("SELECT 1;")},
		"0021_after_a_gap.sql":           {Data: []byte("SELECT 1;")},
		"README.md":                      {Data: []byte("not a migration")},
	}
	got, err := Versions(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"0017_log_index", "0019_chunk_embeddings", "0021_after_a_gap"}; !slices.Equal(got, want) {
		t.Fatalf("versions = %v, want %v", got, want)
	}
	ms, err := migrations(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if ms[0].noTx || !ms[1].noTx {
		t.Fatalf("noTx flags = %v %v", ms[0].noTx, ms[1].noTx)
	}
}
