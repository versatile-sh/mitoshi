package tuning

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const mib = 1 << 20

func cacheAt(key, ref string, mb int64, age, used time.Duration) model.StoredCache {
	created := t0.Add(-age)
	return model.StoredCache{Key: key, Ref: ref, SizeBytes: mb * mib, CreatedAt: created, LastUsedAt: created.Add(used)}
}

func TestCachesAreGroupedByKeyAndTheUnusedAreNamed(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("a1b2c3d4", 8)
	s := model.CacheStore{Count: 4, SizeBytes: 9000 * mib, LimitBytes: 10 * gib, LimitKnown: true, Whole: true, Entries: []model.StoredCache{
		cacheAt("node-Linux-"+hash, "refs/heads/main", 3000, 48*time.Hour, 40*time.Hour),
		cacheAt("node-Linux-"+strings.ToUpper(hash), "refs/pull/7/merge", 3000, 72*time.Hour, 0),
		cacheAt("node-Linux-"+hash, "refs/pull/9/merge", 2000, 30*time.Hour, 0),
		cacheAt("go-1.27.5-build", "refs/heads/main", 1000, time.Hour, 0),
	}}
	r := ReadCaches(s, t0)
	if len(r.Families) != 2 || r.Families[0].Name != "node-Linux-*" || r.Families[0].Entries != 3 || r.Families[0].Refs != 3 {
		t.Fatalf("families = %+v", r.Families)
	}
	if r.Families[1].Name != "go-1.27.5-build" || r.Families[1].NeverUsed != 0 {
		t.Errorf("a cache of an hour ago had no time to be used: %+v", r.Families[1])
	}
	if r.NeverUsed != 2 || r.NeverUsedBytes != 5000*mib || r.Copies != 1 || r.CopiesBytes != 2000*mib {
		t.Errorf("report = %+v", r)
	}
	near(t, "used", r.UsedPct, 87.9, 0.05)
	if r.LifeDays == nil || *r.LifeDays != 3.4 {
		t.Errorf("life = %v", r.LifeDays)
	}
	s.Whole = false
	if r := ReadCaches(s, t0); r.LifeDays != nil || r.PerDayBytes != 0 {
		t.Errorf("a list that was cut tells no pace: %+v", r)
	}
	if r := ReadCaches(model.CacheStore{}, t0); r.Families == nil || r.UsedPct != 0 || r.LifeDays != nil {
		t.Errorf("empty = %+v", r)
	}
}

func TestArtifactsSettleAtTheirRetention(t *testing.T) {
	t.Parallel()
	var list []model.StoredArtifact
	for d := range 10 {
		for s := 1; s <= 2; s++ {
			created := t0.Add(-time.Duration(d+1) * 24 * time.Hour)
			list = append(list, model.StoredArtifact{
				Name: fmt.Sprintf("playwright-report-%d", s), SizeBytes: 50 * mib, CreatedAt: created, ExpiresAt: created.Add(90 * 24 * time.Hour),
			})
		}
	}
	list = append(list, model.StoredArtifact{Name: "old", SizeBytes: gib, Expired: true, CreatedAt: t0.Add(-99 * 24 * time.Hour)})
	r := ReadArtifacts(model.ArtifactStore{Count: 21, Entries: list, Whole: true}, t0)
	if len(r.Families) != 1 || r.Days != 10 || r.SizeBytes != 1000*mib {
		t.Fatalf("report = %+v", r)
	}
	f := r.Families[0]
	if f.Name != "playwright-report-*" || f.Entries != 20 || f.RetentionDays != 90 || f.PerDayBytes != 100*mib || f.KeptBytes != 9000*mib {
		t.Errorf("family = %+v", f)
	}
	if empty := ReadArtifacts(model.ArtifactStore{}, t0); empty.Families == nil || empty.Days != 0 {
		t.Errorf("empty = %+v", empty)
	}
}

func cachedJob(id int64, install int) model.Run {
	return runOf(id, []jobSpec{{name: "build", steps: []any{"Restore cache", 6, "Install dependencies", install, "Build", 60, "Post Restore cache", 9}}})
}

func TestACacheIsWeighedOnlyWhenTheRunsShowAHitAndAMiss(t *testing.T) {
	t.Parallel()
	var mixed, steady []model.Run
	for i := range 8 {
		install := 10
		if i%2 == 0 {
			install = 90
		}
		mixed = append(mixed, cachedJob(int64(i), install))
		steady = append(steady, cachedJob(int64(i), 40+i%3))
	}
	p := CachePays(mixed)
	if len(p) != 1 || p[0].HitPct == nil || *p[0].HitPct != 50 || *p[0].WithS != 10 || *p[0].WithoutS != 90 || *p[0].NetS != 40-15 {
		t.Fatalf("pay = %+v", p)
	}
	if p[0].RestoreS != 6 || p[0].SaveS != 9 || p[0].Jobs != 8 {
		t.Errorf("pay = %+v", p[0])
	}
	if p := CachePays(steady); len(p) != 1 || p[0].HitPct != nil || p[0].NetS != nil {
		t.Errorf("a steady install shows neither: %+v", p)
	}
	if p := CachePays(mixed[:4]); p[0].HitPct != nil {
		t.Errorf("four runs are too few: %+v", p)
	}
	if p := CachePays([]model.Run{runOf(1, pipeline(0))}); p == nil || len(p) != 0 {
		t.Errorf("no cache step: %+v", p)
	}
}

func TestACacheIsWeighedOnEachKindOfRunnerAlone(t *testing.T) {
	t.Parallel()
	var runs []model.Run
	for i := range 8 {
		quick, slow := cachedJob(int64(i), 10+i%3), cachedJob(int64(i), 90+i%3)
		quick.Jobs[0].Labels, slow.Jobs[0].Labels = []string{"ubuntu-latest"}, []string{"macos-latest"}
		quick.Jobs[0].Name, slow.Jobs[0].Name = "build (ubuntu-latest)", "build (macos-latest)"
		quick.Jobs = append(quick.Jobs, slow.Jobs[0])
		runs = append(runs, quick)
	}
	p := CachePays(runs)
	if len(p) != 2 || p[0].Class != "linux" || p[1].Class != "macos" {
		t.Fatalf("one row for each kind of runner: %+v", p)
	}
	for _, one := range p {
		if one.Job != "build" || one.Jobs != 8 || one.HitPct != nil || one.NetS != nil {
			t.Errorf("a slower machine is not a miss: %+v", one)
		}
	}
}

func TestFamiliesOfNames(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"node-cache-Linux-x64-npm-0f3c9ab1":         "node-cache-Linux-x64-npm-*",
		"setup-go-Linux-x64-go-1.27.5-0a1b2c3d4e5f": "setup-go-Linux-x64-go-1.27.5-*",
		"deadbeef-feedface":                         "deadbeef-feedface",
		"plain":                                     "plain",
		"":                                          "",
	} {
		if got := familyOf(in, false); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
	if got := familyOf("report_12/3", true); got != "report_*/*" {
		t.Errorf("numbers = %q", got)
	}
}
