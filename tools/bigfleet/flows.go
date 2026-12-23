package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type jobSpec struct {
	name    string
	shards  int
	seconds int
	after   string
	labels  string
	command string
}

type flow struct {
	name    string
	file    string
	jobs    []jobSpec
	pull    bool
	main    bool
	nightly bool
	weekly  bool
	gates   bool
}

const hosted = "ubuntu-latest"

func ciJobs(language string, shards int) []jobSpec {
	switch language {
	case "go":
		return []jobSpec{{"lint", 1, 70, "", hosted, "golangci-lint run"}, {"test", shards, 190, "", hosted, "go test -race ./..."}, {"build", 1, 80, "test", hosted, "go build ./..."}}
	case "node":
		return []jobSpec{{"lint", 1, 45, "", hosted, "npm run lint"}, {"types", 1, 50, "", hosted, "npm run typecheck"}, {"unit", shards, 130, "", hosted, "npm test"}, {"build", 1, 90, "unit", hosted, "npm run build"}}
	case "jvm":
		return []jobSpec{{"verify", shards, 410, "", "ubuntu-latest-8-cores", "./gradlew check"}, {"package", 1, 100, "verify", hosted, "./gradlew bootJar"}}
	case "python":
		return []jobSpec{{"lint", 1, 25, "", hosted, "ruff check ."}, {"test", shards, 150, "", hosted, "pytest"}}
	}
	return []jobSpec{{"validate", 1, 30, "", hosted, "terraform validate"}, {"plan", 1, 75, "validate", "self-hosted", "terraform plan"}}
}

func flowsOf(r *repo, rng *rand.Rand) []flow {
	if r.kind == never && rng.IntN(2) == 0 {
		return nil
	}
	shards := 1
	if r.kind == busy {
		shards = 2 + rng.IntN(5)
	}
	out := []flow{{name: "ci", file: "ci.yml", jobs: ciJobs(r.language, shards), pull: true, main: true, gates: true}}
	if r.kind == busy || rng.IntN(3) == 0 {
		out = append(out, flow{name: "deploy", file: "deploy.yml", main: true, jobs: []jobSpec{{"image", 1, 120, "", hosted, "docker buildx build ."}, {"staging", 1, 60, "image", "self-hosted", "./deploy.sh staging"}, {"production", 1, 60, "staging", "self-hosted", "./deploy.sh production"}}})
	}
	if r.language == "node" && (r.kind == busy || r.kind == flaky) {
		out = append(out, flow{name: "browser tests", file: "e2e.yml", pull: true, gates: true, jobs: []jobSpec{{"e2e", shards, 260, "", hosted, "npx playwright test"}}})
	}
	if r.kind == busy || r.kind == flaky {
		out = append(out, flow{name: "nightly", file: "nightly.yml", nightly: true, gates: true, jobs: []jobSpec{{"full suite", 1, 900, "", "ubuntu-latest-8-cores", "make nightly"}}})
	}
	if rng.IntN(3) == 0 {
		out = append(out, flow{name: "CodeQL", file: "codeql.yml", weekly: true, jobs: []jobSpec{{"analyze", 1, 240, "", hosted, "github/codeql-action/analyze@v4"}}})
	}
	return out
}

func (f flow) begins(j jobSpec) int {
	if j.after == "" {
		return 0
	}
	i := slices.IndexFunc(f.jobs, func(o jobSpec) bool { return o.name == j.after })
	return f.begins(f.jobs[i]) + f.jobs[i].seconds
}

func (f flow) seconds() int {
	longest := 0
	for _, j := range f.jobs {
		longest = max(longest, f.begins(j)+j.seconds)
	}
	return longest
}

type causeSpec struct {
	language string
	job      int
	lines    []string
}

var causes = []causeSpec{
	{"", 0, []string{"npm error code E401", "npm error 401 Unauthorized - GET https://npm.pkg.github.com/@ORG%2fshared - unauthenticated: User cannot be authenticated with the token provided."}},
	{"", 0, []string{"#4 ERROR: failed to copy: httpReadSeeker: failed open: unexpected status code 429 Too Many Requests - toomanyrequests: You have reached your unauthenticated pull rate limit.", "failed to solve: toomanyrequests: You have reached your unauthenticated pull rate limit."}},
	{"go", 1, []string{"--- FAIL: TestSettlement (0.02s)", "    --- FAIL: TestSettlement/rounds_half_up (0.00s)", "        settlement_test.go:88: got 10.01, want 10.00", "FAIL", "FAIL\tgithub.com/REPO/internal/money\t0.412s"}},
	{"go", 0, []string{"internal/server/handler.go:142:9: ineffectual assignment to err (ineffassign)", "1 issues:", "* ineffassign: 1"}},
	{"go", 1, []string{"WARNING: DATA RACE", "Write at 0x00c0001a4018 by goroutine 34:", "  github.com/REPO/internal/cache.(*Cache).put()", "--- FAIL: TestCacheUnderLoad (0.31s)", "    testing.go:1617: race detected during execution of test", "FAIL\tgithub.com/REPO/internal/cache\t0.840s"}},
	{"node", 0, []string{"src/cart/Cart.tsx", "  41:7  error  'total' is assigned a value but never used  @typescript-eslint/no-unused-vars", "✖ 1 problem (1 error, 0 warnings)"}},
	{"node", 1, []string{"src/api/client.ts(57,11): error TS2345: Argument of type 'string | undefined' is not assignable to parameter of type 'string'."}},
	{"node", 2, []string{" FAIL  src/format/money.test.ts > money > rounds half up", "AssertionError: expected '10.01' to be '10.00'", " Test Files  1 failed | 211 passed (212)"}},
	{"jvm", 0, []string{"ReportWriterTest > keepsTheOrderOfTheRows() FAILED", "    java.lang.AssertionError: expected: <3> but was: <2>", "214 tests completed, 1 failed", "> Task :test FAILED", "Execution failed for task ':test'."}},
	{"jvm", 0, []string{"e: file:///home/runner/work/app/src/main/kotlin/Ledger.kt:88:21 Unresolved reference 'balanceOf'.", "> Task :compileKotlin FAILED"}},
	{"python", 1, []string{"FAILED tests/test_import.py::test_a_large_file - AssertionError: assert 1048576 == 1048575", "1 failed, 318 passed in 74.11s"}},
	{"python", 0, []string{"importer/rows.py:12:8: F401 [*] `json` imported but unused", "Found 1 error."}},
	{"terraform", 1, []string{"Error: Error acquiring the state lock", "Error message: operation error DynamoDB: PutItem, ConditionalCheckFailedException: The conditional request failed"}},
	{"terraform", 0, []string{"Error: Unsupported argument", "  on main.tf line 31, in module \"network\":", "An argument named \"enable_nat\" is not expected here."}},
}

func causeFor(r *repo, rng *rand.Rand) int {
	if r.kind == broken && rng.IntN(10) < 4 {
		return rng.IntN(2)
	}
	for {
		if i := rng.IntN(len(causes)); causes[i].language == r.language {
			return i
		}
	}
}

func (r *repo) jobsOf(x run, now time.Time) []model.Job {
	f := r.flows[x.flow]
	failing := -1
	if x.cause >= 0 {
		failing = min(causes[x.cause].job, len(f.jobs)-1)
	}
	status, _ := r.statusOf(x, now)
	if status == model.StatusQueued {
		return nil
	}
	var out []model.Job
	dead := map[string]bool{}
	for i, j := range f.jobs {
		stopped := dead[j.after]
		if i == failing || stopped {
			dead[j.name] = true
		}
		for shard := range j.shards {
			begin := x.start.Add(x.queue + time.Duration(float64(f.begins(j))*x.pace)*time.Second)
			took := time.Duration(float64(j.seconds)*x.pace*(1-0.06*float64(shard))) * time.Second
			job := model.Job{ID: x.id*jobSlots + int64(len(out)), Name: j.name, Labels: []string{j.labels}, CreatedAt: x.start}
			if j.shards > 1 {
				job.Name = fmt.Sprintf("%s (%d, %d)", j.name, shard+1, j.shards)
			}
			job.URL = fmt.Sprintf("https://github.com/%s/actions/runs/%d/job/%d", r.full(), x.id, job.ID)
			switch {
			case stopped:
				job.Status, job.Conclusion = model.StatusCompleted, model.ConclusionSkipped
				job.StartedAt, job.CompletedAt = &begin, &begin
			case now.Before(begin):
				job.Status = model.StatusQueued
			default:
				end := x.end
				if end == model.ConclusionFailure && (i != failing || shard > 0) {
					end = model.ConclusionSuccess
				}
				dress(&job, j, begin, took, end, now)
			}
			out = append(out, job)
		}
	}
	return out
}

func dress(job *model.Job, spec jobSpec, begin time.Time, took time.Duration, end model.Conclusion, now time.Time) {
	job.StartedAt, job.RunnerName, job.RunnerGroup = &begin, "GitHub Actions "+fmt.Sprint(1000+job.ID%700), "GitHub Actions"
	done := begin.Add(took)
	job.Status, job.Conclusion = model.StatusCompleted, end
	if now.Before(done) {
		job.Status, job.Conclusion = model.StatusInProgress, ""
	} else {
		job.CompletedAt = &done
	}
	steps := []struct {
		name  string
		share float64
	}{{"Set up job", 0.02}, {"Run actions/checkout@v7", 0.03}, {"Restore cache", 0.05}, {"Install", 0.1}, {"Run " + spec.command, 0.78}, {"Complete job", 0.02}}
	from := begin
	for i, s := range steps {
		until := from.Add(time.Duration(s.share * float64(took))).Truncate(time.Second)
		start := from
		step := model.Step{Number: i + 1, Name: s.name, Status: model.StatusQueued}
		switch {
		case now.Before(from):
		case now.Before(until):
			step.Status, step.StartedAt = model.StatusInProgress, &start
		default:
			step.Status, step.Conclusion, step.StartedAt, step.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, &start, &until
			if i == 4 && job.Conclusion != "" {
				step.Conclusion = job.Conclusion
			}
		}
		job.Steps = append(job.Steps, step)
		from = until
	}
}

func (r *repo) logOf(x run, job model.Job, now time.Time) string {
	if job.StartedAt == nil || job.Conclusion == model.ConclusionSkipped {
		return ""
	}
	var b strings.Builder
	line := func(at time.Time, text string) {
		b.WriteString(at.UTC().Format("2006-01-02T15:04:05.0000000Z") + " " + text + "\n")
	}
	for _, s := range job.Steps {
		if s.StartedAt == nil || s.StartedAt.After(now) {
			continue
		}
		line(*s.StartedAt, "##[group]"+s.Name)
		line(*s.StartedAt, "##[endgroup]")
		if s.CompletedAt == nil {
			continue
		}
		if s.Conclusion == model.ConclusionFailure && x.cause >= 0 {
			for _, text := range causes[x.cause].lines {
				line(*s.CompletedAt, strings.NewReplacer("ORG", r.org, "REPO", r.full()).Replace(text))
			}
			line(*s.CompletedAt, "##[error]Process completed with exit code 1.")
			continue
		}
		line(*s.CompletedAt, fmt.Sprintf("done in %.1fs", s.CompletedAt.Sub(*s.StartedAt).Seconds()))
	}
	return b.String()
}
