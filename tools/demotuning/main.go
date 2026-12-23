// Command demotuning writes the sample data of the Performance pages: it gives the runs of the sample repositories their jobs, adds the weeks before them and stores the answers of the real server.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server"
)

const (
	window   = "14d"
	attempts = 200
	settings = `
cost:
  budget:
    monthly_usd: 300
    repos:
      versatile-sh/web-shop: 25
      versatile-sh/mobile-app: 120
delivery:
  versatile-sh/orders-api: "workflow:release"
  versatile-sh/mobile-app: "workflow:release"
`
)

var order = []string{rootRepo, "vxc", "mitoshi", "shinsoku", shop, "orders-api", "design-kit", "mobile-app", "docs-site"}

func main() {
	in := flag.String("in", "web/public/demo", "folder with the runs of the sample repositories")
	out := flag.String("out", "web/public/demo", "folder the answers are written to")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "demotuning:", err)
		os.Exit(1)
	}
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func run(in, out string) error {
	var full model.RunView
	if err := readJSON(filepath.Join(in, "run.json"), &full); err != nil {
		return err
	}
	lists := map[string][]model.RunSummary{}
	for _, name := range order {
		path := filepath.Join(in, "fleet", name, "runs.json")
		if name == rootRepo {
			path = filepath.Join(in, "runs.json")
		}
		var runs []model.RunSummary
		if err := readJSON(path, &runs); err != nil {
			return err
		}
		lists[name] = runs
	}
	told, err := shopFlow(in)
	if err != nil {
		return err
	}
	g, err := newWriter(newWorld(lists, order, full, told), out)
	if err != nil {
		return err
	}
	g.all()
	return g.err
}

type writer struct {
	w       *world
	dir     string
	handler http.Handler
	err     error
}

func newWriter(w *world, dir string) (*writer, error) {
	cfg, err := config.Parse("demo.yml", []byte(settings), nil)
	if err != nil {
		return nil, err
	}
	branches := &model.BranchBook{}
	for _, repo := range w.names {
		branches.Set(repo, "main")
	}
	srv := server.New(server.Deps{
		Hub: w, Source: w, Samples: w, Workflows: w, Branches: branches, UI: fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	}, server.Options{Repos: w.names, Actions: cfg})
	return &writer{w: w, dir: dir, handler: srv.Handler()}, nil
}

func (g *writer) all() {
	for _, path := range []string{"cost/window", "trends/fleet", "delivery", "tuning", "tuning/runners"} {
		g.table(path)
	}
	for _, path := range []string{"cost/month", "queue/plan", "tuning/storage"} {
		g.json(path+".json", g.get(path, "since", window))
	}
	for _, repo := range g.w.names {
		name := strings.TrimPrefix(repo, owner)
		for _, path := range []string{"tuning/storage", "trends/fleet", "queue/plan"} {
			g.json(path+"/"+name+".json", g.get(path, "since", window, "repo", repo))
		}
		g.deliveries(repo, name)
	}
	for _, f := range g.w.specs {
		g.json("trends/fleet/"+f.repo+"-"+f.name+".json", g.get("trends/fleet", "since", window, "repo", owner+f.repo, "workflow", f.name))
		g.whatIf(f)
	}
	g.w.shown = true
	g.json("run/cache.json", g.get("run/cache", "repo", g.w.full.Run.Repo, "id", strconv.FormatInt(g.w.full.Run.ID, 10)))
}

func (g *writer) table(path string) {
	g.json(path+".json", g.get(path, "since", window))
	g.put(path+".csv", g.get(path, "since", window, "format", "csv"))
}

func (g *writer) deliveries(repo, name string) {
	body := g.get("delivery", "since", window, "repo", repo)
	g.json("delivery/"+name+".json", body)
	var got struct {
		Repositories []struct {
			Definition struct{ Kind, Name string }
			Options    []struct{ Kind, Name string }
		}
	}
	if g.err != nil {
		return
	}
	if g.err = json.Unmarshal(body, &got); g.err != nil || len(got.Repositories) != 1 {
		return
	}
	for _, o := range got.Repositories[0].Options {
		if o != got.Repositories[0].Definition {
			g.json("delivery/"+name+"/"+o.Kind+"-"+o.Name+".json", g.get("delivery", "since", window, "repo", repo, "deploy", o.Kind+":"+o.Name))
		}
	}
}

type recorded struct {
	Edits       []string        `json:"edits"`
	After       json.RawMessage `json:"after"`
	Assumptions json.RawMessage `json:"assumptions"`
}

func (g *writer) whatIf(f flowSpec) {
	ask := []string{"since", window, "repo", owner + f.repo, "workflow", f.name}
	base := g.get("tuning/whatif", ask...)
	var got struct {
		Reason string
		Ideas  []struct{ Edits []string }
	}
	if g.err != nil {
		return
	}
	if g.err = json.Unmarshal(base, &got); g.err != nil {
		return
	}
	sets := [][]string{}
	for _, i := range got.Ideas {
		sets = append(sets, i.Edits)
	}
	if f.repo == shop {
		sets = append(sets, grid()...)
	}
	seen := map[string]bool{}
	answers := []recorded{}
	for _, edits := range sets {
		q := slices.Clone(ask)
		for _, e := range edits {
			q = append(q, "edit", e)
		}
		var one recorded
		body := g.get("tuning/whatif", q...)
		if g.err != nil {
			return
		}
		if g.err = json.Unmarshal(body, &one); g.err != nil {
			return
		}
		if key := strings.Join(one.Edits, " "); !seen[key] {
			seen[key] = true
			answers = append(answers, one)
		}
	}
	rows, err := json.Marshal(answers)
	if err != nil {
		g.err = err
		return
	}
	body := append(bytes.TrimSuffix(bytes.TrimSpace(base), []byte("}")), `,"recorded":`...)
	g.json("tuning/whatif/"+f.repo+"-"+f.name+".json", append(append(body, rows...), '}'))
}

func grid() (out [][]string) {
	for _, shards := range []string{"", "shards:browser:2", "shards:browser:3", "shards:browser:4", "shards:browser:5"} {
		for _, runner := range []string{"", "runner:browser:linux-4-cores", "runner:browser:linux-8-cores"} {
			for _, undep := range []string{"", "undep:browser:build"} {
				edits := slices.DeleteFunc([]string{shards, runner, undep}, func(e string) bool { return e == "" })
				if len(edits) > 0 {
					out = append(out, edits)
				}
			}
		}
	}
	return append(out, []string{"undep:build:install"}, []string{"drop:browser:Install%20the%20browser"})
}

func (g *writer) get(path string, params ...string) []byte {
	if g.err != nil {
		return nil
	}
	q := url.Values{}
	for i := 0; i+1 < len(params); i += 2 {
		q.Add(params[i], params[i+1])
	}
	target := "/api/" + path + "?" + q.Encode()
	for range attempts {
		rec := httptest.NewRecorder()
		g.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+target, nil))
		body := rec.Body.Bytes()
		if rec.Code != http.StatusOK {
			g.err = fmt.Errorf("%s: HTTP %d %s", target, rec.Code, bytes.TrimSpace(body))
			return nil
		}
		type part struct {
			Pending int `json:"pending"`
		}
		var open struct {
			part
			Coverage, Reads, PullReads, UsageReads part
		}
		if json.Unmarshal(body, &open) != nil || open.Pending+open.Coverage.Pending+open.Reads.Pending == 0 {
			return body
		}
		time.Sleep(5 * time.Millisecond)
	}
	g.err = fmt.Errorf("%s: still pending", target)
	return nil
}

func (g *writer) put(name string, data []byte) {
	if g.err != nil {
		return
	}
	path := filepath.Join(g.dir, filepath.FromSlash(name))
	if g.err = os.MkdirAll(filepath.Dir(path), 0o755); g.err == nil {
		g.err = os.WriteFile(path, data, fs.FileMode(0o644))
	}
}

func (g *writer) json(name string, body []byte) {
	if g.err != nil {
		return
	}
	var b bytes.Buffer
	if g.err = rows(&b, bytes.TrimSpace(body), 0); g.err != nil {
		g.err = errors.Join(errors.New(name+" of "+strconv.Itoa(len(body))+" bytes"), g.err)
		return
	}
	b.WriteByte('\n')
	g.put(name, b.Bytes())
}

func rows(b *bytes.Buffer, body []byte, depth int) error {
	kind := byte(0)
	if len(body) > 0 {
		kind = body[0]
	}
	object := kind == '{' && depth == 0
	if !object && (kind != '[' || depth > 1) {
		return json.Compact(b, body)
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if _, err := dec.Token(); err != nil {
		return err
	}
	b.WriteByte(kind)
	n := 0
	for ; dec.More(); n++ {
		if n > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n" + strings.Repeat(" ", depth+1))
		if object {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			fmt.Fprintf(b, "%q: ", key)
		}
		var item json.RawMessage
		if err := dec.Decode(&item); err != nil {
			return err
		}
		if err := rows(b, item, depth+1); err != nil {
			return err
		}
	}
	if n > 0 {
		b.WriteString("\n" + strings.Repeat(" ", depth))
	}
	b.WriteByte(map[byte]byte{'{': '}', '[': ']'}[kind])
	return nil
}
