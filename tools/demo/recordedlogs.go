package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	toldLogs = []int64{155229212801, 155229367383, 155230070721, 155230101903, 155239826414, 155249746937, 155249746959}

	vtcPackages = []string{
		"balance", "ciresults", "depwarm", "exec", "fingerprint", "flaky", "gitrepo", "gobin", "golist", "insight", "jsgraph", "order", "otlp", "prebuilt",
		"report", "resultcache", "runrec", "selector", "source", "split", "splitter", "store", "testjson", "timing", "tmpslot", "trace", "tui", "vxengine",
	}
	vtcParts  = map[string]int{"test-shard": 4, "race": 6}
	reVTCPart = regexp.MustCompile(`shard (\d+)(?: of (\d+))?$`)
)

func vtcSays(j model.Job, step model.Step) ([]string, bool) {
	name := strings.TrimPrefix(step.Name, "Run ")
	if part := reVTCPart.FindStringSubmatch(name); part != nil {
		return partSays(j, part[1], part[2], lasted(step)), true
	}
	for _, said := range []struct {
		step  string
		lines []string
	}{
		{"e2e=true", []string{"The change reaches the browser tests: e2e=true", "The change reaches code that differs between systems: portability=true"}},
		{"Build vtc", []string{"go build -o vtc ./cmd/vtc", fmt.Sprintf("built vtc in %.1fs", lasted(step))}},
		{"./action/vxtest", []string{"vxtest v0.9.4 installed"}},
		{"actions/cache/restore", []string{"Cache hit for: timings-main", "Cache restored successfully"}},
		{"actions/cache/save", []string{"Cache saved with key: timings-main"}},
		{"actions/upload-artifact", []string{"With the provided path, there will be 1 file uploaded", "Finished uploading artifact content to blob storage!"}},
		{"actions/download-artifact", []string{"Total of 1 artifact(s) downloaded", "Download artifact has finished successfully"}},
		{"Plan the tests", []string{"The change is known, so only the tests it reaches are planned", "4 parts that take about the same time"}},
		{"Plan the race tests", []string{"6 parts that take about the same time"}},
		{"Install Playwright browsers", []string{"Downloading Chromium 147.0.7709.4", "Downloading Firefox 146.0.1"}},
		{"Jest fixture", []string{fmt.Sprintf("added 287 packages in %.0fs", lasted(step)), "found 0 vulnerabilities"}},
		{"Playwright and Jest", []string{"vtc starts Playwright and Jest", "The reports of both are written"}},
		{"Short temp folder", []string{`The temp folder is C:\t`, "git config --system core.longpaths true", `Defender leaves C:\t alone`}},
		{`echo "VTC`, nil},
		{"The plan and every shard", []string{"test plan: result=success", "test shards: result=success"}},
		{"Every package with tests", []string{"Every package of the plan says ok"}},
		{"Every planned test", []string{"No test is missing, and none ran twice"}},
		{"Merge the timings", []string{"Merged the timings of 4 parts"}},
	} {
		if strings.HasPrefix(name, said.step) {
			return said.lines, true
		}
	}
	if strings.HasPrefix(name, "./action/deps-cache") {
		if strings.HasPrefix(j.Name, "deps ") {
			return []string{"Cache not found for key: deps-linux-6e1f2a", "Downloading what the packages need", "Cache saved with key: deps-linux-6e1f2a"}, true
		}
		return []string{"Cache restored from key: deps-linux-6e1f2a"}, true
	}
	return nil, false
}

func partSays(j model.Job, part, of string, seconds float64) []string {
	base, _, _ := strings.Cut(j.Name, " (")
	k, _ := strconv.Atoi(part)
	n, err := strconv.Atoi(of)
	if err != nil {
		n = max(vtcParts[base], 1)
	}
	flag := ""
	if base == "race" {
		flag = "--race "
	}
	out := []string{fmt.Sprintf("vtc test %s--shard %d/%d", flag, k, n)}
	for i, pkg := range vtcPackages {
		if i%n == k {
			share := float64((i*37+k*11+len(base)*7)%90+10) / 100
			out = append(out, fmt.Sprintf("ok  \tgithub.com/versatile-sh/vtc/internal/%s\t%.3fs", pkg, share*min(seconds/2, 60)))
		}
	}
	return out
}
