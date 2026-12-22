package proof

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
	"github.com/versatile-sh/mitoshi/internal/zipfetch"
)

const secret = "7391"

func artifact(t *testing.T, name string) string {
	t.Helper()
	root := os.Getenv("MITOSHI_REPLAY_PROOF")
	if root == "" {
		t.Skip("MITOSHI_REPLAY_PROOF names the folder with the artifacts of the workflow e2e-replay")
	}
	dir := filepath.Join(root, name)
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func packed(t *testing.T, dir string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.AddFS(os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func open(t *testing.T, raw []byte) *replay.Reader {
	t.Helper()
	for line := range bytes.Lines(raw) {
		if bytes.Contains(line, []byte(secret)) && !bytes.HasPrefix(line, []byte(`{"type":"source"`)) {
			t.Errorf("the recording holds the security code that the test typed: %.200s", line)
		}
	}
	r, err := replay.Open(t.Context(), zipfetch.Bytes(raw), replay.Options{Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func outline(r *replay.Reader) string {
	var b strings.Builder
	for i, s := range r.Replay().Steps {
		mark := " "
		if i+1 == r.Replay().Failed {
			mark = "x"
		}
		b.WriteString(mark + " " + s.Kind + " | " + s.Name + " | " + s.Target + " | " + s.Error + "\n")
	}
	return b.String()
}

func inOrder(t *testing.T, r *replay.Reader, want ...string) {
	t.Helper()
	rest := outline(r)
	for _, one := range want {
		i := strings.Index(rest, one)
		if i < 0 {
			t.Errorf("no step %q in its place:\n%s", one, outline(r))
			return
		}
		rest = rest[i+len(one):]
	}
}

func pageOf(t *testing.T, r *replay.Reader, step int) string {
	t.Helper()
	s := r.Replay().Steps[step-1]
	raw, err := r.Page(max(s.After, s.Before))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestCypressRecordsTheAttemptsThatMatter(t *testing.T) {
	for _, browser := range []string{"electron", "chrome", "firefox"} {
		t.Run(browser, func(t *testing.T) {
			raw := packed(t, artifact(t, "replay-cypress-"+browser))
			art := &e2ereport.Artifact{ID: 1, Name: "cypress", Size: int64(len(raw))}
			if err := e2ereport.Collect(zipfetch.Bytes(raw), art); err != nil {
				t.Fatal(err)
			}
			runs, _ := e2ereport.Build("run", []*e2ereport.Artifact{art})
			if len(runs) != 1 || len(runs[0].Tests) != 3 {
				t.Fatalf("%d runs of %s", len(runs), browser)
			}
			files, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
			if err != nil {
				t.Fatal(err)
			}
			for _, test := range runs[0].Tests {
				title := test.Test.TitlePath[len(test.Test.TitlePath)-1]
				kept := make([]string, 0, len(test.Attempts))
				for _, a := range test.Attempts {
					if i := slices.IndexFunc(a.Media, func(m model.E2EMedia) bool { return m.Kind == model.E2EMediaReplay && m.Available }); i >= 0 {
						kept = append(kept, a.Media[i].Loc.Entry)
					}
				}
				t.Logf("%s: %s, %d attempts, %d recordings", title, test.Test.Outcome, len(test.Attempts), len(kept))
				want := map[string]int{"pays with a saved card": 3, "names the page": 2, "shows the total": 0}[title]
				if len(kept) != want {
					t.Errorf("%s has %d recordings, want %d", title, len(kept), want)
				}
				if title != "pays with a saved card" || len(kept) == 0 {
					continue
				}
				file, err := files.Open(kept[0])
				if err != nil {
					t.Fatal(err)
				}
				var recording bytes.Buffer
				if _, err := recording.ReadFrom(file); err != nil {
					t.Fatal(err)
				}
				_ = file.Close()
				r := open(t, recording.Bytes())
				m := r.Replay()
				t.Logf("%d bytes, %d pages, %d requests, %d console lines, missing %v, cut %v\n%s", recording.Len(), len(m.Pages), len(m.Requests), len(m.Console), m.Missing, m.Cut, outline(r))
				inOrder(t, r, "visit | /cart", "should have.length 2", `get | [value="4242"]`, "check |", `type "••••••••"`, `type "Ring twice"`, "click |", `x assert | should have.text "Payment accepted" | p#status`)
				if m.Failed != len(m.Steps) || len(m.Cut) != 0 || len(m.Requests) < 3 || len(m.Console) == 0 {
					t.Errorf("failed step %d of %d, cut %v, %d requests, %d console lines", m.Failed, len(m.Steps), m.Cut, len(m.Requests), len(m.Console))
				}
				if source, err := r.Source(m.Steps[m.Failed-1].Source[0].File); err != nil || !strings.Contains(source, "Payment accepted") {
					t.Errorf("source: %v, %q", err, source)
				}
				if page := pageOf(t, r, m.Failed); !strings.Contains(page, "Payment pending") || !strings.Contains(page, `value="••••••••"`) || !strings.Contains(page, "Clay pot") {
					t.Errorf("the page of the failure:\n%s", page)
				}
			}
		})
	}
}

func TestOtherToolsWriteTheSameFormat(t *testing.T) {
	for _, tool := range []string{"selenium", "webdriverio", "puppeteer"} {
		t.Run(tool, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(artifact(t, "replay-other"), tool+".replay.ndjson"))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(raw, []byte("46.50")) {
				t.Errorf("the recording holds the sums that the configuration hides")
			}
			r := open(t, raw)
			m := r.Replay()
			t.Logf("%d bytes, %d pages, %d requests, %d console lines, missing %v, cut %v\n%s", len(raw), len(m.Pages), len(m.Requests), len(m.Console), m.Missing, m.Cut, outline(r))
			inOrder(t, r, "open |", "type | [name=code]", `click | [value="4242"]`, "click | [type=submit]", "x action | click | #receipt | ")
			if m.Tool != tool || m.Failed != 5 || len(m.Pages) < 5 || len(m.Requests) == 0 || len(m.Cut) != 0 {
				t.Errorf("tool %q, failed step %d, %d pages, %d requests, cut %v", m.Tool, m.Failed, len(m.Pages), len(m.Requests), m.Cut)
			}
			if page := pageOf(t, r, 5); !strings.Contains(page, "Payment pending") || !strings.Contains(page, `value="••••••••"`) || !strings.Contains(page, "Clay pot") {
				t.Errorf("the page of the failure:\n%s", page)
			}
		})
	}
}
