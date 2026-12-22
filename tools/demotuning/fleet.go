package main

import (
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	owner    = "versatile-sh/"
	rootRepo = "vtc"
	linux    = "ubuntu-latest"
	large    = "ubuntu-latest-8-cores"
	macos    = "macos-latest"
	windows  = "windows-latest"
	bench    = "bench-01"
)

type stepSpec struct {
	name string
	s    float64
}

type jobSpec struct {
	id     string
	labels []string
	needs  []string
	parts  []string
	scale  []float64
	cores  int
	cpu    float64
	mem    float64
	steps  []stepSpec
}

type flowSpec struct {
	repo   string
	name   string
	since  float64
	factor float64
	misses int
	jobs   []jobSpec
}

func job(id, command string, s float64, before ...stepSpec) jobSpec {
	steps := append([]stepSpec{{"Set up job", 2}, {"Run actions/checkout@v5", 4}}, before...)
	return jobSpec{id: id, labels: []string{linux}, steps: append(steps, stepSpec{"Run " + command, s}, stepSpec{"Post Run actions/checkout@v5", 1})}
}

func (j jobSpec) on(labels ...string) jobSpec { j.labels = labels; return j }

func (j jobSpec) needing(ids ...string) jobSpec { j.needs = ids; return j }

func (j jobSpec) split(parts string, scale ...float64) jobSpec {
	j.parts, j.scale = strings.Split(parts, " "), scale
	return j
}

func (j jobSpec) sampled(cores int, cpu, mem float64) jobSpec {
	j.cores, j.cpu, j.mem = cores, cpu, mem
	return j
}

func node(install float64, more ...stepSpec) []stepSpec {
	return append([]stepSpec{{"Run actions/setup-node@v6", 9}, {"Run npm ci", install}}, more...)
}

func golang(s float64) stepSpec { return stepSpec{"Run actions/setup-go@v6", s} }

func flows() []flowSpec {
	browsers := stepSpec{"Run npx playwright install --with-deps", 46}
	pods := stepSpec{"Install the pods", 148}
	buildx := stepSpec{"Set up Docker Buildx", 12}
	return []flowSpec{
		{repo: "vtc", name: "lint", jobs: []jobSpec{
			job("golangci-lint", "golangci-lint run ./...", 92, golang(21)), job("vxlint", "vxlint ./...", 38, golang(19)), job("actionlint", "actionlint", 11),
		}},
		{repo: "vxc", name: "ci", since: 6, factor: 0.78, jobs: []jobSpec{
			job("lint", "vxlint ./...", 41, golang(14)),
			job("build", "go build ./cmd/vxc", 48, golang(14)).split("ubuntu-latest windows-latest macos-latest", 1, 1.9, 1.3),
			job("test", "go test ./...", 205, golang(14)).needing("build").split("1 2 3 4", 1.02, 0.94, 1.05, 0.98),
			job("golden", "go test ./internal/golden", 164, golang(14)).needing("build"),
		}},
		{repo: "mitoshi", name: "ci", misses: 2, jobs: []jobSpec{
			job("go", "go test -race ./...", 412, golang(18)).sampled(4, 93, 61),
			job("web", "npx vp test run", 96, node(38, stepSpec{"Run npx tsc --noEmit", 31}, stepSpec{"Run npx vp lint", 22})...),
			job("security", "govulncheck ./...", 44, golang(18)),
			job("layout", "npx playwright test", 390, node(38, stepSpec{"Restore the browser cache", 34})...).needing("web").split("1/3 2/3 3/3", 0.72, 1.62, 0.7),
			job("lighthouse", "node scripts/lighthouse.mjs", 118, node(38)...).needing("web"),
		}},
		{repo: "shinsoku", name: "ci", jobs: []jobSpec{
			job("check", "go vet ./...", 24, golang(16)), job("test", "go test ./...", 88, golang(16)),
			job("bench", "go test -bench . ./bench", 236, golang(4)).needing("test").on("self-hosted", "linux", bench),
		}},
		{repo: "web-shop", name: "ci", since: 4.5, factor: 1.08, misses: 4, jobs: []jobSpec{
			job("install", "npm run build:icons", 6, node(74)...), job("lint", "npm run lint", 58, node(74)...), job("typecheck", "npx tsc --noEmit", 66, node(74)...),
			job("unit", "npm test", 148, node(74)...).needing("install").split("1/3 2/3 3/3", 0.94, 1.08, 0.98),
			job("build", "npm run build", 162, node(74)...).needing("install").sampled(4, 71, 58),
			job("browser", "npm run test:browser", 300, node(74, browsers)...).needing("build").on(large).split("1/4 2/4 3/4 4/4", 0.66, 0.7, 1.98, 0.66).sampled(8, 17, 29),
			job("preview", "npm run deploy:preview", 52, node(74)...).needing("build"),
		}},
		{repo: "orders-api", name: "ci", since: 4.2, factor: 1.34, jobs: []jobSpec{
			job("build", "go build ./...", 54, golang(23)), job("unit", "go test ./...", 116, golang(23)),
			job("integration", "go test -tags integration ./...", 318, golang(23), stepSpec{"Run docker compose up --wait", 41}).needing("build").split("postgres-16 postgres-17", 0.92, 1.06).sampled(4, 64, 93),
			job("contract", "go test ./contract", 72, golang(23)).needing("build"), job("image", "docker build .", 133, buildx).needing("build"),
		}},
		{repo: "orders-api", name: "release", jobs: []jobSpec{job("publish", "docker push ghcr.io/versatile-sh/orders-api", 46, buildx, stepSpec{"Run docker build .", 128})}},
		{repo: "design-kit", name: "ci", jobs: []jobSpec{
			job("lint", "npm run lint", 34, node(41)...), job("typecheck", "npx tsc --noEmit", 28, node(41)...), job("test", "npx vitest run", 73, node(41)...),
			job("visual", "npm run test:visual", 187, node(41, browsers)...).needing("test"), job("bundle-size", "npm run size", 26, node(41)...).needing("test"),
		}},
		{repo: "design-kit", name: "release", jobs: []jobSpec{job("publish", "npm publish", 14, node(41)...)}},
		{repo: "mobile-app", name: "ci", misses: 2, jobs: []jobSpec{
			job("lint", "npm run lint", 44, node(62)...), job("unit", "npm test", 104, node(62)...),
			job("build-android", "./gradlew assembleRelease", 512, node(62, stepSpec{"Set up JDK 21", 24}, stepSpec{"Restore the Gradle cache", 71})...).needing("unit").sampled(4, 88, 95),
			job("build-ios", "xcodebuild build", 604, node(74, pods)...).needing("unit").on(macos),
			job("screens", "xcodebuild test", 910, node(74, pods)...).needing("unit").on(macos).split("phone tablet", 1.25, 0.8),
		}},
		{repo: "mobile-app", name: "release", jobs: []jobSpec{job("sign", "fastlane release", 420, pods).on(macos)}},
		{repo: "docs-site", name: "pages", jobs: []jobSpec{job("build", "npm run build", 47, node(29)...), job("links", "npm run check:links", 33, node(29)...).needing("build")}},
	}
}

func jobsOf(v model.RunView) []jobSpec {
	needs := map[string]string{"test-shard": "test-plan", "race": "race-plan", "portability": "changes", "e2e-browsers": "changes", "test": "test-shard", "race-check": "race", "portability-check": "portability"}
	var out []jobSpec
	for _, j := range v.Jobs {
		id, part, _ := strings.Cut(strings.TrimSuffix(j.Name, ")"), " (")
		spec := jobSpec{id: id, labels: j.Labels, scale: []float64{1}}
		if part != "" {
			spec.parts = []string{part}
		}
		if need := needs[id]; need != "" {
			spec.needs = []string{need}
		}
		for _, s := range j.Steps {
			if s.StartedAt != nil && s.CompletedAt != nil {
				spec.steps = append(spec.steps, stepSpec{s.Name, min(s.CompletedAt.Sub(*s.StartedAt).Seconds(), 1200)})
			}
		}
		if len(spec.steps) > 0 {
			out = append(out, spec)
		}
	}
	slices.SortStableFunc(out, func(a, b jobSpec) int { return len(a.needs) - len(b.needs) })
	return out
}

type cacheSpec struct {
	key    string
	mib    int
	copies int
	unused int
	per    int
}

type artifactSpec struct {
	name string
	mib  int
	days int
	per  int
}

type storeSpec struct {
	caches    []cacheSpec
	artifacts []artifactSpec
}

func stores() map[string]storeSpec {
	return map[string]storeSpec{
		"vtc":        {[]cacheSpec{{"setup-go-Linux-x64-go-1.27.5-", 412, 5, 0, 18}, {"golangci-lint-", 96, 4, 1, 30}, {"playwright-1.58-", 310, 2, 0, 60}}, []artifactSpec{{"timings", 1, 90, 3}, {"coverage", 6, 14, 6}}},
		"vxc":        {[]cacheSpec{{"setup-go-Linux-x64-go-1.27.5-", 388, 4, 1, 20}, {"setup-go-Windows-x64-go-1.27.5-", 402, 3, 1, 26}, {"setup-go-macOS-arm64-go-1.27.5-", 377, 3, 0, 26}}, []artifactSpec{{"golden-diff", 3, 30, 9}}},
		"mitoshi":    {[]cacheSpec{{"setup-go-Linux-x64-go-1.27.5-", 524, 5, 1, 16}, {"node-cache-Linux-x64-npm-", 143, 6, 2, 14}, {"browsers-linux-1.58-", 341, 2, 0, 70}}, []artifactSpec{{"layout-report", 74, 30, 5}, {"lighthouse", 9, 30, 5}}},
		"shinsoku":   {[]cacheSpec{{"setup-go-Linux-x64-go-1.27.5-", 211, 2, 0, 40}}, []artifactSpec{{"bench", 1, 90, 12}}},
		"web-shop":   {[]cacheSpec{{"node-cache-Linux-x64-npm-", 286, 14, 9, 8}, {"next-build-Linux-", 418, 9, 5, 9}, {"browsers-linux-1.58-", 341, 4, 2, 30}}, []artifactSpec{{"browser-report-1", 48, 90, 5}, {"browser-report-2", 51, 90, 5}, {"browser-report-3", 137, 90, 5}, {"browser-report-4", 46, 90, 5}, {"bundle", 22, 14, 6}}},
		"orders-api": {[]cacheSpec{{"setup-go-Linux-x64-go-1.27.5-", 463, 5, 1, 17}, {"buildx-orders-", 690, 4, 3, 22}}, []artifactSpec{{"integration-logs", 11, 90, 5}, {"image", 184, 1, 7}}},
		"design-kit": {[]cacheSpec{{"node-cache-Linux-x64-npm-", 121, 3, 1, 32}}, []artifactSpec{{"visual-diff", 33, 90, 14}}},
		"mobile-app": {[]cacheSpec{{"gradle-", 1240, 4, 2, 30}, {"pods-macOS-", 612, 3, 1, 34}, {"node-cache-Linux-x64-npm-", 174, 3, 0, 40}}, []artifactSpec{{"app-release.apk", 88, 90, 16}, {"screens-phone", 121, 90, 16}, {"screens-tablet", 134, 90, 16}}},
		"docs-site":  {[]cacheSpec{{"node-cache-Linux-x64-npm-", 74, 1, 0, 90}}, []artifactSpec{{"github-pages", 12, 1, 60}}},
	}
}

func (s storeSpec) cacheStore(repo string, now time.Time) model.CacheStore {
	out := model.CacheStore{LimitBytes: model.DefaultCacheLimit, Whole: true}
	for _, c := range s.caches {
		for i := range c.copies {
			made := now.Add(-time.Duration(c.per*(i+1)) * time.Hour)
			last, ref := now.Add(-time.Duration(1+3*i)*time.Hour), "refs/heads/main"
			if i >= c.copies-c.unused {
				last, ref = made, "refs/pull/"+hexOf(repo, c.key, string(rune('a'+i)))[:3]+"/merge"
			}
			out.Entries = append(out.Entries, model.StoredCache{ID: int64(len(out.Entries) + 1), Key: c.key + hexOf(repo, c.key, string(rune('a'+i)))[:16], Ref: ref, SizeBytes: int64(c.mib)<<20 + int64(i)<<17, CreatedAt: made, LastUsedAt: last})
			out.SizeBytes += out.Entries[len(out.Entries)-1].SizeBytes
		}
	}
	out.Count = len(out.Entries)
	return out
}

func (s storeSpec) artifactStore(now time.Time) model.ArtifactStore {
	out := model.ArtifactStore{Whole: true}
	for _, a := range s.artifacts {
		for at := now.Add(-time.Duration(a.per) * time.Hour); now.Sub(at) < time.Duration(min(a.days, 14))*24*time.Hour; at = at.Add(-time.Duration(a.per) * time.Hour) {
			out.Entries = append(out.Entries, model.StoredArtifact{ID: int64(len(out.Entries) + 1), Name: a.name, SizeBytes: int64(a.mib) << 20, CreatedAt: at, ExpiresAt: at.Add(time.Duration(a.days) * 24 * time.Hour)})
		}
	}
	out.Count = len(out.Entries)
	return out
}
