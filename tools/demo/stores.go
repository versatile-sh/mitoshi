package main

import (
	"context"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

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
		"web-shop":   {[]cacheSpec{{"packages-", 286, 14, 9, 8}, {"image-layers-", 418, 9, 5, 9}, {"browser-packages-", 341, 4, 2, 30}}, []artifactSpec{{"shop-build", 38, 90, 5}, {"browser-tests", 4, 90, 5}, {"unit-tests", 1, 90, 5}, {"api-tests", 1, 90, 5}}},
		"orders-api": {[]cacheSpec{{"setup-go-Linux-x64-go-1.27.5-", 463, 5, 1, 17}, {"buildx-orders-", 690, 4, 3, 22}}, []artifactSpec{{"integration-logs", 11, 90, 5}, {"image", 184, 1, 7}}},
		"design-kit": {[]cacheSpec{{"node-cache-Linux-x64-npm-", 121, 3, 1, 32}}, []artifactSpec{{"visual-diff", 33, 90, 14}}},
		"mobile-app": {[]cacheSpec{{"gradle-", 1240, 4, 2, 30}, {"pods-macOS-", 612, 3, 1, 34}, {"node-cache-Linux-x64-npm-", 174, 3, 0, 40}}, []artifactSpec{{"app-release.apk", 88, 90, 16}, {"screens-phone", 121, 90, 16}, {"screens-tablet", 134, 90, 16}}},
		"docs-site":  {[]cacheSpec{{"node-cache-Linux-x64-npm-", 74, 1, 0, 90}}, []artifactSpec{{"github-pages", 12, 1, 60}}},
	}
}

func (s storeSpec) cacheStore(repo string) model.CacheStore {
	out := model.CacheStore{LimitBytes: model.DefaultCacheLimit, Whole: true}
	for _, c := range s.caches {
		for i := range c.copies {
			made := now.Add(-time.Duration(c.per*(i+1)) * time.Hour)
			last, ref := now.Add(-time.Duration(1+3*i)*time.Hour), "refs/heads/main"
			if i >= c.copies-c.unused {
				last, ref = made, "refs/pull/"+shaOf(repo, c.key, string(rune('a'+i)))[:3]+"/merge"
			}
			out.Entries = append(out.Entries, model.StoredCache{ID: int64(len(out.Entries) + 1), Key: c.key + shaOf(repo, c.key, string(rune('a'+i)))[:16], Ref: ref, SizeBytes: int64(c.mib)<<20 + int64(i)<<17, CreatedAt: made, LastUsedAt: last})
			out.SizeBytes += out.Entries[len(out.Entries)-1].SizeBytes
		}
	}
	out.Count = len(out.Entries)
	return out
}

func (s storeSpec) artifactStore() model.ArtifactStore {
	out := model.ArtifactStore{Whole: true}
	for _, a := range s.artifacts {
		for at := now.Add(-time.Duration(a.per) * time.Hour); now.Sub(at) < time.Duration(min(a.days, 14))*24*time.Hour; at = at.Add(-time.Duration(a.per) * time.Hour) {
			out.Entries = append(out.Entries, model.StoredArtifact{ID: int64(len(out.Entries) + 1), Name: a.name, SizeBytes: int64(a.mib) << 20, CreatedAt: at, ExpiresAt: at.Add(time.Duration(a.days) * 24 * time.Hour)})
		}
	}
	out.Count = len(out.Entries)
	return out
}

func storeOf(repo string) storeSpec { return stores()[strings.TrimPrefix(repo, owner)] }

func (l *longWorld) CacheUsage(_ context.Context, repo string) (model.CacheUsage, error) {
	s := storeOf(repo).cacheStore(repo)
	return model.CacheUsage{Count: s.Count, SizeBytes: s.SizeBytes}, nil
}

func (l *longWorld) Caches(_ context.Context, repo string) (model.CacheStore, error) {
	return storeOf(repo).cacheStore(repo), nil
}

func (l *longWorld) Artifacts(_ context.Context, repo string) (model.ArtifactStore, error) {
	return storeOf(repo).artifactStore(), nil
}
