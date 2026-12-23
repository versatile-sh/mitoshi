package store

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/atomicfile"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	fileMode = 0o600
	dirMode  = 0o700
)

type repoIndex struct {
	runs  map[model.RunRef]model.Run
	lines int
}

type fileStore struct {
	mu     sync.Mutex
	dir    string
	repos  map[string]*repoIndex
	heads  map[string]auditHead
	tokens *tokenBook

	e2eStep sync.Mutex
	localFollows
	localBoards

	keeping sync.RWMutex
	closed  bool
}

type fileAudit struct {
	Tenant string `json:"tenant"`
	model.AuditEntry
	Seq  int64  `json:"seq,omitempty"`
	Prev string `json:"prev,omitempty"`
	Hash string `json:"hash,omitempty"`
}

func openFile(dir string) (*fileStore, error) {
	if dir == "" {
		return nil, errors.New("store: file dsn needs a directory")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, dirMode); err != nil {
		return nil, err
	}
	f := &fileStore{dir: abs, repos: map[string]*repoIndex{}}
	f.localFollows = localFollows{edit: f.editFollows}
	f.localBoards = localBoards{edit: f.editBoards}
	return f, nil
}

func (f *fileStore) repoDir(repo string) (string, error) {
	owner, name, err := splitRepo(repo)
	if err != nil {
		return "", err
	}
	return f.contained(filepath.Join(f.dir, owner, strings.ToLower(name)))
}

func (f *fileStore) contained(path string) (string, error) {
	rel, err := filepath.Rel(f.dir, path)
	if err != nil || rel == ".." || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrInvalidRef
	}
	return path, nil
}

func (f *fileStore) samplesPath(ref model.RunRef) (string, error) {
	d, err := f.repoDir(ref.Repo)
	if err != nil {
		return "", err
	}
	if !validName(ref.Provider) {
		return "", ErrInvalidRef
	}
	return f.contained(filepath.Join(d, "samples", fmt.Sprintf("%s-%d-%d.ndjson", ref.Provider, ref.ID, ref.Attempt)))
}

func (f *fileStore) logPath(ref model.RunRef, jobID int64) (string, error) {
	d, err := f.repoDir(ref.Repo)
	if err != nil {
		return "", err
	}
	if !validName(ref.Provider) || jobID <= 0 {
		return "", ErrInvalidRef
	}
	return f.contained(filepath.Join(d, "logs", fmt.Sprintf("%s-%d-%d-%d.log", ref.Provider, ref.ID, ref.Attempt, jobID)))
}

func (f *fileStore) PutJobLog(ctx context.Context, ref model.RunRef, jobID int64, text string) error {
	if err := validRef(ref); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return err
	}
	path, err := f.logPath(ref, jobID)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".log-*")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(text)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

func (f *fileStore) JobLog(ctx context.Context, ref model.RunRef, jobID int64) (string, bool, error) {
	if err := validRef(ref); err != nil {
		return "", false, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return "", false, err
	}
	path, err := f.logPath(ref, jobID)
	if err != nil {
		return "", false, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(raw), true, nil
}

func appendLine(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return appendRaw(path, [][]byte{raw})
}

func appendRaw(path string, lines [][]byte) error { return appendTo(path, lines, false) }

func appendDurable(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return appendTo(path, [][]byte{raw}, true)
}

func appendTo(path string, lines [][]byte, durable bool) error {
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	var buf bytes.Buffer
	for _, l := range lines {
		buf.Write(l)
		buf.WriteByte('\n')
	}
	fh, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, fileMode)
	if err != nil {
		return err
	}
	err = trimTornTail(fh)
	if err == nil {
		_, err = fh.Write(buf.Bytes())
	}
	if err == nil && durable {
		err = fh.Sync()
	}
	if cerr := fh.Close(); err == nil {
		err = cerr
	}
	return err
}

func trimTornTail(fh *os.File) error {
	st, err := fh.Stat()
	if err != nil || st.Size() == 0 {
		return err
	}
	last := make([]byte, 1)
	if _, err := fh.ReadAt(last, st.Size()-1); err != nil || last[0] == '\n' {
		return err
	}
	const chunk = 4096
	end := st.Size()
	for end > 0 {
		start := max(end-chunk, 0)
		buf := make([]byte, end-start)
		if _, err := fh.ReadAt(buf, start); err != nil {
			return err
		}
		if i := bytes.LastIndexByte(buf, '\n'); i >= 0 {
			return fh.Truncate(start + int64(i) + 1)
		}
		end = start
	}
	return fh.Truncate(0)
}

func readLines(path string, fn func(line []byte)) error {
	fh, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = fh.Close() }()
	rd := bufio.NewReader(fh)
	for {
		line, err := rd.ReadBytes('\n')
		if t := bytes.TrimSpace(line); len(t) > 0 && err == nil {
			fn(t)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func writeAtomic(path string, lines [][]byte) error {
	if len(lines) == 0 {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return replaceFile(path, func(w io.Writer) error {
		var buf bytes.Buffer
		for _, l := range lines {
			buf.Write(l)
			buf.WriteByte('\n')
		}
		_, err := w.Write(buf.Bytes())
		return err
	})
}

func replaceFile(path string, write func(io.Writer) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".compact-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if err := fillTemp(tmp, write); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return atomicfile.SyncDir(filepath.Dir(path))
}

func fillTemp(tmp *os.File, write func(io.Writer) error) (err error) {
	defer func() {
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
	}()
	if err = write(tmp); err != nil {
		return err
	}
	if err = tmp.Chmod(fileMode); err != nil {
		return err
	}
	return tmp.Sync()
}

func filterLines(path string, keep func(line []byte) bool) (int, error) {
	var kept [][]byte
	removed := 0
	err := readLines(path, func(line []byte) {
		if keep(line) {
			kept = append(kept, append([]byte(nil), line...))
		} else {
			removed++
		}
	})
	if err != nil || removed == 0 {
		return 0, err
	}
	return removed, writeAtomic(path, kept)
}

func (f *fileStore) index(repo string) (*repoIndex, error) {
	dir, err := f.repoDir(repo)
	if err != nil {
		return nil, err
	}
	if idx, ok := f.repos[dir]; ok {
		return idx, nil
	}
	idx := &repoIndex{runs: map[model.RunRef]model.Run{}}
	err = readLines(filepath.Join(dir, "runs.jsonl"), func(line []byte) {
		if r, err := runOf(line); err == nil && validRef(r.RunRef) == nil {
			idx.runs[r.RunRef] = r
			idx.lines++
		}
	})
	if err != nil {
		return nil, err
	}
	if idx.lines > 0 {
		f.repos[dir] = idx
	}
	return idx, nil
}

func (f *fileStore) PutRun(ctx context.Context, r model.Run) error {
	if err := validRef(r.RunRef); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, r.Repo); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	idx, err := f.index(r.Repo)
	if err != nil {
		return err
	}
	dir, _ := f.repoDir(r.Repo)
	if err := appendLine(filepath.Join(dir, "runs.jsonl"), r); err != nil {
		return err
	}
	cp, err := cloneRun(r)
	if err != nil {
		return err
	}
	idx.runs[r.RunRef] = cp
	idx.lines++
	f.repos[dir] = idx
	return nil
}

func cloneRun(r model.Run) (model.Run, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return model.Run{}, err
	}
	var out model.Run
	return out, json.Unmarshal(raw, &out)
}

func (f *fileStore) GetRun(ctx context.Context, ref model.RunRef) (model.Run, bool, error) {
	if err := validRef(ref); err != nil {
		return model.Run{}, false, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return model.Run{}, false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	idx, err := f.index(ref.Repo)
	if err != nil {
		return model.Run{}, false, err
	}
	r, ok := idx.runs[ref]
	if !ok {
		return model.Run{}, false, nil
	}
	cp, err := cloneRun(r)
	return cp, err == nil, err
}

func (f *fileStore) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	idx, err := f.index(repo)
	if err != nil {
		return nil, err
	}
	var out []model.Run
	for _, r := range idx.runs {
		if r.Repo == repo && matchesRun(opt, r) {
			cp, err := cloneRun(r)
			if err != nil {
				return nil, err
			}
			out = append(out, cp)
		}
	}
	return limitRuns(out, opt.Limit), nil
}

// CountRuns counts every stored run of repo created at or after since, however many there are.
func (f *fileStore) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	var c model.RunCount
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return c, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	idx, err := f.index(repo)
	if err != nil {
		return c, err
	}
	for _, r := range idx.runs {
		if r.Repo == repo {
			c = countRun(c, r, since)
		}
	}
	return c, nil
}

func (f *fileStore) PutSamples(ctx context.Context, ref model.RunRef, s []model.Sample) error {
	if err := validRef(ref); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return err
	}
	if len(s) == 0 {
		return nil
	}
	lines := make([][]byte, 0, len(s))
	for _, x := range s {
		raw, err := json.Marshal(x)
		if err != nil {
			return err
		}
		lines = append(lines, raw)
	}
	path, err := f.samplesPath(ref)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return appendRaw(path, lines)
}

func (f *fileStore) Samples(ctx context.Context, ref model.RunRef) (map[int64][]model.Sample, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return nil, err
	}
	path, err := f.samplesPath(ref)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[sampleKey]model.Sample{}
	err = readLines(path, func(line []byte) {
		var s model.Sample
		if json.Unmarshal(line, &s) == nil {
			seen[keyOf(s)] = s
		}
	})
	if err != nil {
		return nil, err
	}
	all := make([]model.Sample, 0, len(seen))
	for _, s := range seen {
		all = append(all, s)
	}
	return groupSamples(all), nil
}

func (f *fileStore) PutAnalysis(ctx context.Context, a model.Analysis) error {
	if err := validRef(a.Run); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, a.Run.Repo); err != nil {
		return err
	}
	dir, err := f.repoDir(a.Run.Repo)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return appendLine(filepath.Join(dir, "analyses.jsonl"), a)
}

func (f *fileStore) Analyses(ctx context.Context, ref model.RunRef) ([]model.Analysis, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return nil, err
	}
	dir, err := f.repoDir(ref.Repo)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.Analysis
	err = readLines(filepath.Join(dir, "analyses.jsonl"), func(line []byte) {
		var a model.Analysis
		if json.Unmarshal(line, &a) == nil && a.Run == ref {
			out = append(out, a)
		}
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, err
}

func (f *fileStore) Audit(ctx context.Context, e model.AuditEntry) error {
	tenant, err := tenantForAudit(ctx, e)
	if err != nil {
		return err
	}
	e = normalizeAudit(e)
	f.mu.Lock()
	defer f.mu.Unlock()
	path := filepath.Join(f.dir, "audit.jsonl")
	if f.heads == nil {
		if f.heads, err = loadAuditHeads(path); err != nil {
			return err
		}
	}
	head := f.heads[tenant]
	row := fileAudit{Tenant: tenant, AuditEntry: e, Seq: head.seq + 1, Prev: head.hash, Hash: ChainHash(head.hash, tenant, e)}
	if err := appendDurable(path, row); err != nil {
		return err
	}
	f.heads[tenant] = auditHead{seq: row.Seq, hash: row.Hash}
	return nil
}

func loadAuditHeads(path string) (map[string]auditHead, error) {
	heads := map[string]auditHead{}
	err := readLines(path, func(line []byte) {
		var a fileAudit
		if json.Unmarshal(line, &a) != nil {
			return
		}
		if a.Seq == 0 {
			h := heads[a.Tenant]
			h.seq++
			heads[a.Tenant] = h
			return
		}
		if a.Seq >= heads[a.Tenant].seq {
			heads[a.Tenant] = auditHead{seq: a.Seq, hash: a.Hash}
		}
	})
	return heads, err
}

func (f *fileStore) ScanAudit(ctx context.Context, tenant string, after int64, desc bool, limit int) ([]ChainedEntry, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var rows []ChainedEntry
	var legacy int64
	err := readLines(filepath.Join(f.dir, "audit.jsonl"), func(line []byte) {
		var a fileAudit
		if json.Unmarshal(line, &a) != nil || a.Tenant != tenant {
			return
		}
		if a.Seq == 0 {
			legacy++
			a.Seq = legacy
		}
		rows = append(rows, ChainedEntry{Seq: a.Seq, Tenant: a.Tenant, AuditEntry: a.AuditEntry, Prev: a.Prev, Hash: a.Hash})
	})
	if err != nil {
		return nil, err
	}
	return window(rows, after, desc, limit), nil
}

func window(rows []ChainedEntry, after int64, desc bool, limit int) []ChainedEntry {
	var out []ChainedEntry
	for i := range rows {
		r := rows[i]
		if desc {
			r = rows[len(rows)-1-i]
		}
		if (desc && after > 0 && r.Seq >= after) || (!desc && r.Seq <= after) {
			continue
		}
		out = append(out, r)
		if len(out) == limit {
			break
		}
	}
	return out
}

func (f *fileStore) PruneAudit(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return filterLines(filepath.Join(f.dir, "audit.jsonl"), func(line []byte) bool {
		var a fileAudit
		return json.Unmarshal(line, &a) != nil || !a.T.Before(before)
	})
}

func (f *fileStore) AuditEntries(ctx context.Context, tenant string) ([]model.AuditEntry, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.AuditEntry
	err := readLines(filepath.Join(f.dir, "audit.jsonl"), func(line []byte) {
		var a fileAudit
		if json.Unmarshal(line, &a) == nil && a.Tenant == tenant {
			out = append(out, a.AuditEntry)
		}
	})
	return out, err
}

func (f *fileStore) eachRepo(fn func(repo, dir string) error) error {
	owners, err := os.ReadDir(f.dir)
	if err != nil {
		return err
	}
	for _, o := range owners {
		if !o.IsDir() || !validName(o.Name()) {
			continue
		}
		names, err := os.ReadDir(filepath.Join(f.dir, o.Name()))
		if err != nil {
			return err
		}
		for _, n := range names {
			if !n.IsDir() || !validName(n.Name()) {
				continue
			}
			if err := fn(o.Name()+"/"+n.Name(), filepath.Join(f.dir, o.Name(), n.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *fileStore) Prune(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	cutoff := before.UnixNano()
	total := 0
	err := f.eachRepo(func(_, dir string) error {
		pruneLogs(filepath.Join(dir, "logs"), before)
		files, err := os.ReadDir(filepath.Join(dir, "samples"))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, fe := range files {
			if fe.IsDir() || !strings.HasSuffix(fe.Name(), ".ndjson") {
				continue
			}
			n, err := filterLines(filepath.Join(dir, "samples", fe.Name()), func(line []byte) bool {
				var s model.Sample
				return json.Unmarshal(line, &s) != nil || s.T.UnixNano() >= cutoff
			})
			if err != nil {
				return err
			}
			total += n
		}
		return nil
	})
	return total, err
}

func pruneLogs(dir string, before time.Time) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, fe := range files {
		if fe.IsDir() || !strings.HasSuffix(fe.Name(), ".log") {
			continue
		}
		if info, err := fe.Info(); err == nil && info.ModTime().Before(before) {
			_ = os.Remove(filepath.Join(dir, fe.Name()))
		}
	}
}

func (f *fileStore) PruneAnalyses(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	err := f.eachRepo(func(repo, dir string) error {
		n, err := filterLines(filepath.Join(dir, "analyses.jsonl"), func(line []byte) bool {
			var a model.Analysis
			return json.Unmarshal(line, &a) != nil || !a.At.Before(before)
		})
		if err != nil {
			return err
		}
		total += n
		pn, err := f.pruneTestResults(dir, before)
		if err != nil {
			return err
		}
		total += pn
		delete(f.repos, dir)
		idx, err := f.index(repo)
		if err != nil {
			return err
		}
		dropped := 0
		for ref, r := range idx.runs {
			if r.CreatedAt.Before(before) {
				delete(idx.runs, ref)
				dropped++
			}
		}
		total += dropped
		if dropped == 0 && idx.lines == len(idx.runs) {
			return nil
		}
		lines := make([][]byte, 0, len(idx.runs))
		for _, r := range idx.runs {
			raw, err := json.Marshal(r)
			if err != nil {
				return err
			}
			lines = append(lines, raw)
		}
		idx.lines = len(idx.runs)
		return writeAtomic(filepath.Join(dir, "runs.jsonl"), lines)
	})
	return total, err
}

func (f *fileStore) Close() error {
	f.keeping.Lock()
	defer f.keeping.Unlock()
	f.closed = true
	return nil
}
