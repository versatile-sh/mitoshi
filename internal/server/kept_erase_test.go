package server

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/store"
)

func keptKeys(t *testing.T, dir string) (about, others []string) {
	t.Helper()
	err := filepath.WalkDir(filepath.Join(dir, "~cache"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		head, _, err := keptAnswer(path)
		if err != nil {
			return err
		}
		var entry struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(head, &entry); err != nil {
			return err
		}
		key := filepath.Base(filepath.Dir(path)) + " " + entry.Key
		if strings.Contains(strings.ToLower(entry.Key), "o/r") {
			about = append(about, key)
		} else {
			others = append(others, key)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return about, others
}

func TestNothingAServerKeptOfARepositoryIsLeftAfterItIsErased(t *testing.T) {
	ownFolders(t)
	gh, dir := newPageGitHub(t), t.TempDir()
	s := serveFor(t, gh.URL, dir)
	s.refresh(t, "repo=o/r")
	openEveryPage(t, s, "first view")
	s.stop()
	about, others := keptKeys(t, dir)
	if len(about) < 20 {
		t.Fatalf("the server kept only %q", about)
	}
	st, err := store.Open("file:" + dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	rep, err := st.(store.Eraser).EraseRepo(t.Context(), "O/R", false)
	if err != nil {
		t.Fatal(err)
	}
	left, stay := keptKeys(t, dir)
	if len(left) != 0 || rep.Rows["cache_entries"] != len(about) {
		t.Errorf("erased %d of %d kept answers; still there: %q", rep.Rows["cache_entries"], len(about), left)
	}
	if len(stay) != len(others) {
		t.Errorf("%d answers that are not about the repository are left, want %d: %q", len(stay), len(others), others)
	}
}
