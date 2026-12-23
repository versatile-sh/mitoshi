package store

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxMemoryRuns           = 5000
	maxMemorySamplesPerRun  = 50000
	maxMemoryAudit          = 10000
	maxMemoryAnalysesPerRun = 50
)

type memRun struct {
	raw     []byte
	created time.Time
	seq     uint64
}

type memAnalysis struct {
	at  time.Time
	raw []byte
}

type memAudit struct {
	tenant string
	entry  model.AuditEntry
	seq    int64
	prev   string
	hash   string
}

type auditHead struct {
	seq  int64
	hash string
}

type memory struct {
	mu         sync.RWMutex
	seq        uint64
	runs       map[model.RunRef]memRun
	samples    map[model.RunRef]map[sampleKey][]byte
	analyses   map[model.RunRef][]memAnalysis
	audit      []memAudit
	heads      map[string]auditHead
	marks      markBook
	cache      map[string]model.CacheEntry
	prefs      map[string][]byte
	quarantine map[string][]model.QuarantineEntry
	tokens     *tokenBook
	logs       map[logKey]string
	results    map[resultKey]model.TestResult
	e2e        map[model.RunRef]memE2E
	e2eStep    sync.Mutex
	ui         map[model.RunRef]uiBlob
	follows    followBook
	localFollows
}

type logKey struct {
	ref model.RunRef
	job int64
}

func newMemory() *memory {
	m := &memory{
		runs:     map[model.RunRef]memRun{},
		samples:  map[model.RunRef]map[sampleKey][]byte{},
		analyses: map[model.RunRef][]memAnalysis{},
	}
	m.localFollows = localFollows{edit: m.editFollows}
	return m
}

func (m *memory) PutRun(ctx context.Context, r model.Run) error {
	if err := validRef(r.RunRef); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, r.Repo); err != nil {
		return err
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	m.runs[r.RunRef] = memRun{raw: raw, created: r.CreatedAt, seq: m.seq}
	for len(m.runs) > maxMemoryRuns {
		m.evictOldest()
	}
	return nil
}

func (m *memory) evictOldest() {
	var victim model.RunRef
	var best memRun
	first := true
	for ref, mr := range m.runs {
		if first || mr.created.Before(best.created) || (mr.created.Equal(best.created) && mr.seq < best.seq) {
			victim, best, first = ref, mr, false
		}
	}
	delete(m.runs, victim)
	delete(m.samples, victim)
	delete(m.analyses, victim)
}

func (m *memory) GetRun(ctx context.Context, ref model.RunRef) (model.Run, bool, error) {
	if err := validRef(ref); err != nil {
		return model.Run{}, false, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return model.Run{}, false, err
	}
	m.mu.RLock()
	mr, ok := m.runs[ref]
	m.mu.RUnlock()
	if !ok {
		return model.Run{}, false, nil
	}
	var r model.Run
	if err := json.Unmarshal(mr.raw, &r); err != nil {
		return model.Run{}, false, err
	}
	return r, true, nil
}

func (m *memory) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return nil, err
	}
	m.mu.RLock()
	var out []model.Run
	for ref, mr := range m.runs {
		if ref.Repo != repo {
			continue
		}
		var r model.Run
		if err := json.Unmarshal(mr.raw, &r); err != nil {
			m.mu.RUnlock()
			return nil, err
		}
		if matchesRun(opt, r) {
			out = append(out, r)
		}
	}
	m.mu.RUnlock()
	return limitRuns(out, opt.Limit), nil
}

// CountRuns counts every stored run of repo created at or after since, however many there are.
func (m *memory) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	var c model.RunCount
	if _, err := tenantForRepo(ctx, repo); err != nil {
		return c, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for ref, mr := range m.runs {
		if ref.Repo != repo || mr.created.Before(since) {
			continue
		}
		var r model.Run
		if err := json.Unmarshal(mr.raw, &r); err != nil {
			return c, err
		}
		c = countRun(c, r, since)
	}
	return c, nil
}

func (m *memory) PutJobLog(ctx context.Context, ref model.RunRef, jobID int64, text string) error {
	if err := validRef(ref); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.logs == nil {
		m.logs = map[logKey]string{}
	}
	m.logs[logKey{ref, jobID}] = text
	if len(m.logs) > maxMemoryRuns {
		for k := range m.logs {
			if k.ref != ref {
				delete(m.logs, k)
				break
			}
		}
	}
	return nil
}

func (m *memory) JobLog(ctx context.Context, ref model.RunRef, jobID int64) (string, bool, error) {
	if err := validRef(ref); err != nil {
		return "", false, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return "", false, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	text, ok := m.logs[logKey{ref, jobID}]
	return text, ok, nil
}

func (m *memory) PutSamples(ctx context.Context, ref model.RunRef, s []model.Sample) error {
	if err := validRef(ref); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return err
	}
	raws := make(map[sampleKey][]byte, len(s))
	for _, x := range s {
		raw, err := json.Marshal(x)
		if err != nil {
			return err
		}
		raws[keyOf(x)] = raw
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.samples[ref]
	if cur == nil {
		cur = map[sampleKey][]byte{}
		m.samples[ref] = cur
	}
	for k, raw := range raws {
		cur[k] = raw
	}
	if over := len(cur) - maxMemorySamplesPerRun; over > 0 {
		keys := make([]sampleKey, 0, len(cur))
		for k := range cur {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i].t < keys[j].t })
		for _, k := range keys[:over] {
			delete(cur, k)
		}
	}
	return nil
}

func (m *memory) Samples(ctx context.Context, ref model.RunRef) (map[int64][]model.Sample, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	all := make([]model.Sample, 0, len(m.samples[ref]))
	for _, raw := range m.samples[ref] {
		var s model.Sample
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		all = append(all, s)
	}
	return groupSamples(all), nil
}

func (m *memory) PutAnalysis(ctx context.Context, a model.Analysis) error {
	if err := validRef(a.Run); err != nil {
		return err
	}
	if _, err := tenantForRepo(ctx, a.Run.Repo); err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	list := append(m.analyses[a.Run], memAnalysis{at: a.At, raw: raw})
	if len(list) > maxMemoryAnalysesPerRun {
		list = append([]memAnalysis(nil), list[len(list)-maxMemoryAnalysesPerRun:]...)
	}
	m.analyses[a.Run] = list
	return nil
}

func (m *memory) Analyses(ctx context.Context, ref model.RunRef) ([]model.Analysis, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	if _, err := tenantForRepo(ctx, ref.Repo); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.Analysis
	for _, ma := range m.analyses[ref] {
		var a model.Analysis
		if err := json.Unmarshal(ma.raw, &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}

func (m *memory) Audit(ctx context.Context, e model.AuditEntry) error {
	tenant, err := tenantForAudit(ctx, e)
	if err != nil {
		return err
	}
	e = normalizeAudit(e)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.heads == nil {
		m.heads = map[string]auditHead{}
	}
	head := m.heads[tenant]
	hash := ChainHash(head.hash, tenant, e)
	m.audit = append(m.audit, memAudit{tenant: tenant, entry: e, seq: head.seq + 1, prev: head.hash, hash: hash})
	m.heads[tenant] = auditHead{seq: head.seq + 1, hash: hash}
	if len(m.audit) > maxMemoryAudit {
		m.audit = append([]memAudit(nil), m.audit[len(m.audit)-maxMemoryAudit:]...)
	}
	return nil
}

func (m *memory) AuditEntries(ctx context.Context, tenant string) ([]model.AuditEntry, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.AuditEntry
	for _, a := range m.audit {
		if a.tenant == tenant {
			out = append(out, a.entry)
		}
	}
	return out, nil
}

func (m *memory) Prune(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for ref, cur := range m.samples {
		for k := range cur {
			if k.t < before.UnixNano() {
				delete(cur, k)
				n++
			}
		}
		if len(cur) == 0 {
			delete(m.samples, ref)
		}
	}
	return n, nil
}

func (m *memory) PruneAnalyses(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.pruneTestResults(before)
	for ref, list := range m.analyses {
		kept := list[:0]
		for _, ma := range list {
			if ma.at.Before(before) {
				n++
				continue
			}
			kept = append(kept, ma)
		}
		if len(kept) == 0 {
			delete(m.analyses, ref)
		} else {
			m.analyses[ref] = kept
		}
	}
	for ref, mr := range m.runs {
		if mr.created.Before(before) {
			delete(m.runs, ref)
			n++
		}
	}
	return n, nil
}

func (m *memory) Close() error { return nil }

func (m *memory) ScanAudit(ctx context.Context, tenant string, after int64, desc bool, limit int) ([]ChainedEntry, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []ChainedEntry
	for i := range m.audit {
		a := m.audit[i]
		if desc {
			a = m.audit[len(m.audit)-1-i]
		}
		if a.tenant != tenant || (desc && after > 0 && a.seq >= after) || (!desc && a.seq <= after) {
			continue
		}
		out = append(out, ChainedEntry{Seq: a.seq, Tenant: a.tenant, AuditEntry: a.entry, Prev: a.prev, Hash: a.hash})
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (m *memory) PruneAudit(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.audit[:0:0]
	for _, a := range m.audit {
		if !a.entry.T.Before(before) {
			kept = append(kept, a)
		}
	}
	n := len(m.audit) - len(kept)
	m.audit = kept
	return n, nil
}
