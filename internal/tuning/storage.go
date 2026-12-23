package tuning

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	unusedSlack    = time.Minute
	unusedAge      = 24 * time.Hour
	maxFamilies    = 60
	cacheLifeDays  = 7
	minCompareS    = 5
	minCompareGain = 0.4
	hitWithin      = 0.3
	maxPayRows     = 60
)

// CacheFamily is the caches whose keys differ only in their hash. NeverUsed counts those older than a day that no run ever restored.
type CacheFamily struct {
	Name           string    `json:"name"`
	Entries        int       `json:"entries"`
	Refs           int       `json:"refs"`
	SizeBytes      int64     `json:"size_bytes"`
	NeverUsed      int       `json:"never_used"`
	NeverUsedBytes int64     `json:"never_used_bytes"`
	LastUsedAt     time.Time `json:"last_used_at"`
}

// CacheReport is what the caches of a repository take and how close they are to the size at which the platform starts to evict them.
// Copies are entries that hold a key another branch saved too; LifeDays is how long an entry lives at the present pace, null when it is not known.
type CacheReport struct {
	Count          int           `json:"count"`
	SizeBytes      int64         `json:"size_bytes"`
	LimitBytes     int64         `json:"limit_bytes"`
	LimitKnown     bool          `json:"limit_known"`
	UsedPct        float64       `json:"used_pct"`
	Listed         int           `json:"listed"`
	Whole          bool          `json:"whole"`
	NeverUsed      int           `json:"never_used"`
	NeverUsedBytes int64         `json:"never_used_bytes"`
	Copies         int           `json:"copies"`
	CopiesBytes    int64         `json:"copies_bytes"`
	PerDayBytes    int64         `json:"per_day_bytes"`
	LifeDays       *float64      `json:"life_days"`
	Families       []CacheFamily `json:"families"`
}

// ArtifactFamily is the artifacts whose names differ only in a number or a hash.
// KeptBytes is what they settle at when every day adds as much as the days listed.
type ArtifactFamily struct {
	Name          string  `json:"name"`
	Entries       int     `json:"entries"`
	SizeBytes     int64   `json:"size_bytes"`
	LargestBytes  int64   `json:"largest_bytes"`
	RetentionDays float64 `json:"retention_days"`
	PerDayBytes   int64   `json:"per_day_bytes"`
	KeptBytes     int64   `json:"kept_bytes"`
}

// ArtifactReport is what the artifacts of a repository take; Days is how far back the listed ones reach.
type ArtifactReport struct {
	Count     int              `json:"count"`
	Listed    int              `json:"listed"`
	Whole     bool             `json:"whole"`
	SizeBytes int64            `json:"size_bytes"`
	Days      float64          `json:"days"`
	Families  []ArtifactFamily `json:"families"`
}

var (
	hashPart   = regexp.MustCompile(`^(?:[0-9a-fA-F]{7,}|[A-Za-z0-9+=]{20,})$`)
	numberPart = regexp.MustCompile(`^[0-9]+$`)
	separators = regexp.MustCompile(`[-_/|]+`)
)

func varies(part string, numbers bool) bool {
	if numbers && numberPart.MatchString(part) {
		return true
	}
	return hashPart.MatchString(part) && strings.ContainsAny(part, "0123456789")
}

func familyOf(name string, numbers bool) string {
	var b strings.Builder
	last := 0
	put := func(part string) {
		if varies(part, numbers) {
			part = "*"
		}
		b.WriteString(part)
	}
	for _, at := range separators.FindAllStringIndex(name, -1) {
		put(name[last:at[0]])
		b.WriteString(name[at[0]:at[1]])
		last = at[1]
	}
	put(name[last:])
	return b.String()
}

func (f *CacheFamily) add(e model.StoredCache, unused bool) {
	f.Entries++
	f.SizeBytes += e.SizeBytes
	if e.LastUsedAt.After(f.LastUsedAt) {
		f.LastUsedAt = e.LastUsedAt
	}
	if unused {
		f.NeverUsed++
		f.NeverUsedBytes += e.SizeBytes
	}
}

type cacheGroups struct {
	families map[string]*CacheFamily
	refs     map[string]map[string]bool
	keys     map[string]string
	oldest   time.Time
	bytes    int64
}

func (g *cacheGroups) add(e model.StoredCache, now time.Time, out *CacheReport) {
	name := familyOf(e.Key, false)
	f := g.families[name]
	if f == nil {
		f = &CacheFamily{Name: name}
		g.families[name], g.refs[name] = f, map[string]bool{}
	}
	unused := now.Sub(e.CreatedAt) >= unusedAge && e.LastUsedAt.Sub(e.CreatedAt) <= unusedSlack
	f.add(e, unused)
	g.refs[name][e.Ref] = true
	if unused {
		out.NeverUsed++
		out.NeverUsedBytes += e.SizeBytes
	}
	ref, again := g.keys[e.Key]
	if again && ref != e.Ref {
		out.Copies++
		out.CopiesBytes += e.SizeBytes
	}
	if !again {
		g.keys[e.Key] = e.Ref
	}
	g.bytes += e.SizeBytes
	if g.oldest.IsZero() || e.CreatedAt.Before(g.oldest) {
		g.oldest = e.CreatedAt
	}
}

// ReadCaches groups the caches of a repository by key and finds those that nothing restored, as of now.
func ReadCaches(s model.CacheStore, now time.Time) CacheReport {
	out := CacheReport{
		Count: s.Count, SizeBytes: s.SizeBytes, LimitBytes: s.LimitBytes, LimitKnown: s.LimitKnown, Listed: len(s.Entries), Whole: s.Whole,
		Families: []CacheFamily{},
	}
	if s.LimitBytes > 0 {
		out.UsedPct = round1(100 * float64(s.SizeBytes) / float64(s.LimitBytes))
	}
	g := cacheGroups{families: map[string]*CacheFamily{}, refs: map[string]map[string]bool{}, keys: map[string]string{}}
	for _, e := range s.Entries {
		g.add(e, now, &out)
	}
	for name, f := range g.families {
		f.Refs = len(g.refs[name])
		out.Families = append(out.Families, *f)
	}
	slices.SortFunc(out.Families, func(a, b CacheFamily) int {
		return cmp.Or(cmp.Compare(b.SizeBytes, a.SizeBytes), strings.Compare(a.Name, b.Name))
	})
	out.Families = out.Families[:min(len(out.Families), maxFamilies)]
	days := now.Sub(g.oldest).Hours() / 24
	if g.oldest.IsZero() || days < 1 || !s.Whole {
		return out
	}
	out.PerDayBytes = int64(float64(g.bytes) / days)
	if out.PerDayBytes > 0 && s.LimitBytes > 0 {
		life := round1(math.Min(cacheLifeDays, float64(s.LimitBytes)/float64(out.PerDayBytes)))
		out.LifeDays = &life
	}
	return out
}

// ReadArtifacts groups the artifacts of a repository by name and says what each group keeps at its retention, as of now.
func ReadArtifacts(s model.ArtifactStore, now time.Time) ArtifactReport {
	out := ArtifactReport{Count: s.Count, Listed: len(s.Entries), Whole: s.Whole, Families: []ArtifactFamily{}}
	families, retention := map[string]*ArtifactFamily{}, map[string][]float64{}
	var oldest time.Time
	for _, a := range s.Entries {
		if a.Expired {
			continue
		}
		name := familyOf(a.Name, true)
		f := families[name]
		if f == nil {
			f = &ArtifactFamily{Name: name}
			families[name] = f
		}
		f.Entries++
		f.SizeBytes += a.SizeBytes
		f.LargestBytes = max(f.LargestBytes, a.SizeBytes)
		retention[name] = append(retention[name], math.Round(a.ExpiresAt.Sub(a.CreatedAt).Hours()/24))
		out.SizeBytes += a.SizeBytes
		if oldest.IsZero() || a.CreatedAt.Before(oldest) {
			oldest = a.CreatedAt
		}
	}
	if !oldest.IsZero() {
		out.Days = math.Max(1, round1(now.Sub(oldest).Hours()/24))
	}
	for name, f := range families {
		f.RetentionDays = detect.Median(retention[name])
		f.PerDayBytes = int64(float64(f.SizeBytes) / out.Days)
		f.KeptBytes = max(f.SizeBytes, int64(float64(f.PerDayBytes)*f.RetentionDays))
		out.Families = append(out.Families, *f)
	}
	slices.SortFunc(out.Families, func(a, b ArtifactFamily) int {
		return cmp.Or(cmp.Compare(b.KeptBytes, a.KeptBytes), strings.Compare(a.Name, b.Name))
	})
	out.Families = out.Families[:min(len(out.Families), maxFamilies)]
	return out
}

// CachePay weighs what a cache costs a job on one class of runner against what it saves. HitPct, WithS, WithoutS and NetS are null when the runs do not show both a hit and a miss.
type CachePay struct {
	Workflow string   `json:"workflow"`
	Job      string   `json:"job"`
	Class    string   `json:"class"`
	Jobs     int      `json:"jobs"`
	RestoreS float64  `json:"restore_s"`
	SaveS    float64  `json:"save_s"`
	WithS    *float64 `json:"with_s"`
	WithoutS *float64 `json:"without_s"`
	HitPct   *float64 `json:"hit_pct"`
	NetS     *float64 `json:"net_s"`
}

type payKey struct{ workflow, job, class string }

type payAcc struct{ restore, save, install []float64 }

// CachePays reads from the jobs of the runs how long each one spends to restore and save its caches, and how much faster its install and setup are with a hit.
// A job on several classes of runner is weighed on each alone: a slower machine is not a miss.
func CachePays(runs []model.Run) []CachePay {
	seen := map[payKey]*payAcc{}
	for _, r := range runs {
		for _, j := range r.Executions() {
			if !finished(j) || j.Conclusion != model.ConclusionSuccess {
				continue
			}
			restore, save, install, cached := cacheTimes(j)
			if !cached {
				continue
			}
			k := payKey{r.Workflow, model.JobKey(j), cost.Class(j)}
			if seen[k] == nil {
				seen[k] = &payAcc{}
			}
			seen[k].restore = append(seen[k].restore, restore)
			seen[k].save = append(seen[k].save, save)
			seen[k].install = append(seen[k].install, install)
		}
	}
	out := make([]CachePay, 0, len(seen))
	for k, a := range seen {
		out = append(out, a.weigh(k))
	}
	slices.SortFunc(out, func(a, b CachePay) int {
		return cmp.Or(cmp.Compare(b.RestoreS+b.SaveS, a.RestoreS+a.SaveS), strings.Compare(a.Workflow+"\x00"+a.Job+"\x00"+a.Class, b.Workflow+"\x00"+b.Job+"\x00"+b.Class))
	})
	return out[:min(len(out), maxPayRows)]
}

func cacheTimes(j model.Job) (restore, save, install float64, cached bool) {
	for _, s := range j.Steps {
		d := detect.StepDurationS(s, time.Time{})
		name := strings.ToLower(s.Name)
		post := strings.HasPrefix(name, "post ")
		switch detect.StepKind(s.Name) {
		case detect.KindCache:
			cached = true
			if post || strings.Contains(name, "save") {
				save += d
			} else {
				restore += d
			}
		case detect.KindInstall, detect.KindSetup:
			if !post {
				install += d
			}
		}
	}
	return restore, save, install, cached
}

func (a *payAcc) weigh(k payKey) CachePay {
	out := CachePay{Workflow: k.workflow, Job: k.job, Class: k.class, Jobs: len(a.install), RestoreS: detect.Median(a.restore), SaveS: detect.Median(a.save)}
	if len(a.install) < minToCompare {
		return out
	}
	s := slices.Clone(a.install)
	slices.Sort(s)
	quarter := (len(s) + 3) / 4
	fast, slow := s[quarter-1], s[len(s)-quarter]
	if slow-fast < minCompareS || slow-fast < minCompareGain*slow {
		return out
	}
	hits := 0
	for _, v := range s {
		if v <= fast+hitWithin*(slow-fast) {
			hits++
		}
	}
	share := float64(hits) / float64(len(s))
	pct, net := round1(100*share), round1(share*(slow-fast)-out.RestoreS-out.SaveS)
	out.WithS, out.WithoutS, out.HitPct, out.NetS = &fast, &slow, &pct, &net
	return out
}
