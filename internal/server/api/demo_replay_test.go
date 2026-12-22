package api

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

var update = flag.Bool("update", false, "write the replays of the demo again")

const (
	demoFiles = "../../../web/public/demo/run/e2e"
	recorded  = "../../replay/testdata"
)

var demoReplays = map[string][]string{
	"ea9c3f6d3e0c34f917334f1b7ab7a895": {"checkout-1.zip", "checkout-2.zip", "checkout-3.zip"},
}

func demoReplay(t *testing.T, spec, file string, m model.E2EMedia, retry int) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(recorded, file))
	if err != nil {
		t.Fatal(err)
	}
	r, err := replay.Open(t.Context(), zipfetch.Bytes(raw), replay.Options{Dir: t.TempDir(), Spec: spec})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	files := map[string][]byte{}
	put := func(name string, body []byte, err error) {
		if err != nil {
			t.Fatalf("%s of %s: %v", name, file, err)
		}
		files[m.ID+name] = body
	}
	whole := r.Replay()
	doc, err := json.Marshal(replayAnswer{Media: m.ID, Kind: m.Kind, Retry: retry, Replay: whole})
	put(".json", append(doc, '\n'), err)
	for n := range whole.Pages {
		body, err := r.Page(n + 1)
		put(fmt.Sprintf("/page-%d.html", n+1), body, err)
	}
	for n := range whole.Frames {
		body, _, err := r.Frame(n + 1)
		put(fmt.Sprintf("/frame-%d.jpg", n+1), body, err)
	}
	for n, f := range whole.Files {
		if !f.Held {
			continue
		}
		text, err := r.Source(n + 1)
		body, _ := json.Marshal(replaySource{Path: f.Path, Text: text})
		put(fmt.Sprintf("/source-%d.json", n+1), append(body, '\n'), err)
	}
	return files
}

func TestTheReplaysOfTheDemoAreWhatTheServerAnswers(t *testing.T) {
	want := map[string][]byte{}
	for id, recordings := range demoReplays {
		raw, err := os.ReadFile(filepath.Join(demoFiles, "test", id+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var test model.E2ETestDetail
		if err := json.Unmarshal(raw, &test); err != nil {
			t.Fatal(err)
		}
		for retry, a := range test.Attempts {
			i := slices.IndexFunc(a.Media, func(m model.E2EMedia) bool { return m.Replay })
			if i < 0 {
				t.Fatalf("attempt %d of the demo test %s has no media with a replay", retry, id)
			}
			for name, body := range demoReplay(t, test.Test.Spec, recordings[retry], a.Media[i], retry) {
				want[name] = body
			}
		}
	}
	dir := filepath.Join(demoFiles, "replay")
	if *update {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		for name, body := range want {
			at := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, body, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	found, size := 0, 0
	err := fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if !bytes.Equal(got, want[name]) {
			t.Errorf("%s is not what the server answers: run go test ./internal/server/api -run Demo -update", name)
		}
		found, size = found+1, size+len(got)
		return err
	})
	if err != nil || found != len(want) || size > 1<<20 {
		t.Errorf("%d files of %d, %d bytes: %v", found, len(want), size, err)
	}
}
