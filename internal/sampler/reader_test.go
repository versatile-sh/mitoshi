package sampler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type fakeAPI struct {
	json  map[string]string
	files map[string][]byte
}

func (f *fakeAPI) GetJSON(_ context.Context, path string, v any) error {
	body, ok := f.json[path]
	if !ok {
		return errors.New("404")
	}
	return json.Unmarshal([]byte(body), v)
}

func (f *fakeAPI) Get(_ context.Context, path string) (*http.Response, error) {
	b, ok := f.files[path]
	if !ok {
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
}

func checkRunsJSON(t *testing.T, entries ...[3]string) string {
	t.Helper()
	var sb strings.Builder
	sb.WriteString(`{"check_runs":[`)
	for i, e := range entries {
		if i > 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `{"name":%q,"app":{"slug":"github-actions"},"external_id":%q,"output":{"text":%q}}`, e[0], e[1], e[2])
	}
	sb.WriteString(`]}`)
	return sb.String()
}

func TestGitHubSamplesFromCheckRuns(t *testing.T) {
	t.Parallel()
	textA, _ := EncodeText(ramp(4), 0)
	other := ramp(2)
	for i := range other {
		other[i].JobID = 0
	}
	textB, _ := EncodeText(other, 0)
	api := &fakeAPI{json: map[string]string{
		"/repos/o/r/commits/abc/check-runs?per_page=100": checkRunsJSON(t,
			[3]string{CheckRunPrefix + "build", "99/1/7/build", "intro\n" + textA},
			[3]string{CheckRunPrefix + "lint", "99/1/8/lint", textB},
			[3]string{CheckRunPrefix + "other-run", "100/1/9/x", textA},
			[3]string{"unrelated check", "", textA},
		),
	}}
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 99, Attempt: 1}, SHA: "abc"}
	got, err := newGitHubSamples(api).Samples(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[7]) != 4 || len(got[8]) != 2 || got[8][0].JobID != 8 {
		t.Fatalf("got %d jobs: %v", len(got), got)
	}
}

func TestGitHubSamplesFallsBackToArtifactsForCompletedRuns(t *testing.T) {
	t.Parallel()
	var nd bytes.Buffer
	for _, s := range ramp(3) {
		b, _ := jsonLine(s)
		nd.Write(b)
	}
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("mitoshi-samples.ndjson")
	w.Write(nd.Bytes())
	skip, _ := zw.Create("notes.txt")
	skip.Write([]byte("ignored"))
	zw.Close()
	api := &fakeAPI{
		json: map[string]string{
			"/repos/o/r/commits/abc/check-runs?per_page=100": `{"check_runs":[]}`,
			"/repos/o/r/actions/runs/99/artifacts?per_page=100": `{"artifacts":[
				{"name":"mitoshi-samples-build-0","expired":false,"archive_download_url":"https://x/zip/1"},
				{"name":"mitoshi-samples-old-0","expired":true,"archive_download_url":"https://x/zip/2"},
				{"name":"coverage","expired":false,"archive_download_url":"https://x/zip/3"}]}`,
		},
		files: map[string][]byte{"https://x/zip/1": zb.Bytes()},
	}
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 99, Attempt: 1}, SHA: "abc", Status: model.StatusCompleted}
	got, err := newGitHubSamples(api).Samples(context.Background(), run)
	if err != nil || len(got[7]) != 3 {
		t.Fatalf("got %v %v", got, err)
	}
	run.Status = model.StatusInProgress
	got, _ = newGitHubSamples(api).Samples(context.Background(), run)
	if len(got) != 0 {
		t.Fatal("artifacts are only read for completed runs")
	}
}

func TestTheChecksOfACommitAreAskedForMoreOftenWhileASamplerWritesThere(t *testing.T) {
	t.Parallel()
	relayed := checkRunsJSON(t, [3]string{CheckRunPrefix + "build", "99/1/7/build", ""})
	for name, test := range map[string]struct {
		held string
		want time.Duration
	}{
		"a sampler writes":            {relayed, checkRunEvery},
		"with its sign written plain": {strings.ReplaceAll(relayed, "·", `\u00b7`), checkRunEvery},
		"other checks only":           {checkRunsJSON(t, [3]string{"build", "", ""}), 2 * time.Minute},
		"nothing":                     {"", 2 * time.Minute},
	} {
		if got := relayAge([]byte(test.held)); got != test.want {
			t.Errorf("%s: asked again after %v, want %v", name, got, test.want)
		}
	}
}

func TestGitHubSamplesEmptyWithoutError(t *testing.T) {
	t.Parallel()
	got, err := newGitHubSamples(&fakeAPI{}).Samples(context.Background(), model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 1}, SHA: "x", Status: model.StatusCompleted})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestParseExternalID(t *testing.T) {
	t.Parallel()
	r, a, j, ok := parseExternalID("99/2/7/my/job")
	if !ok || r != 99 || a != 2 || j != 7 {
		t.Fatalf("got %d %d %d %v", r, a, j, ok)
	}
	if _, _, _, ok := parseExternalID("junk"); ok {
		t.Fatal("junk accepted")
	}
}

func TestGitHubSamplesIgnoresForeignAndUnidentifiedCheckRuns(t *testing.T) {
	t.Parallel()
	anon := ramp(4)
	for i := range anon {
		anon[i].JobID = 0
	}
	text, _ := EncodeText(anon, 0)
	body := fmt.Sprintf(`{"check_runs":[
		{"name":%[1]q,"app":{"slug":"evil-app"},"external_id":"99/1/7/build","output":{"text":%[2]q}},
		{"name":%[1]q,"app":{"slug":"github-actions"},"external_id":"","output":{"text":%[2]q}},
		{"name":%[1]q,"app":{"slug":"github-actions"},"external_id":"99/1/8/lint","output":{"text":%[2]q}}]}`, CheckRunPrefix+"x", text)
	api := &fakeAPI{json: map[string]string{"/repos/o/r/commits/abc/check-runs?per_page=100": body}}
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 99, Attempt: 1}, SHA: "abc"}
	got, err := newGitHubSamples(api).Samples(context.Background(), run)
	if err != nil || len(got) != 1 || len(got[8]) != 4 {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestSamplesFromZipRejectsTooManyEntries(t *testing.T) {
	t.Parallel()
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for i := 0; i <= maxZipEntries; i++ {
		w, _ := zw.Create(fmt.Sprintf("f%d.ndjson", i))
		w.Write([]byte("{}\n"))
	}
	zw.Close()
	if _, err := samplesFromZip(zb.Bytes()); err == nil {
		t.Fatal("expected an error for too many entries")
	}
}

func TestReadNDJSONStopsAtTheSampleCap(t *testing.T) {
	t.Parallel()
	line := "{\"t\":\"2026-01-01T00:00:00Z\"}\n"
	got, err := ReadNDJSON(strings.NewReader(strings.Repeat(line, maxRunSamples+10)))
	if err != nil || len(got) != maxRunSamples {
		t.Fatalf("got %d %v", len(got), err)
	}
}
