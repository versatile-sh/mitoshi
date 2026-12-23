package detect

import (
	"strings"
	"unicode"
)

// Step kinds assigned by StepKind.
const (
	KindSetup    = "setup"
	KindCheckout = "checkout"
	KindCache    = "cache"
	KindInstall  = "install"
	KindBuild    = "build"
	KindTest     = "test"
	KindLint     = "lint"
	KindUpload   = "upload"
	KindOther    = "other"
)

const (
	nameStart = "^"
	nameEnd   = "$"
)

var kindRules = []struct{ kind, words string }{
	{KindBuild, "^ build, ^ building, ^ compile, ^ compiling"},
	{KindCheckout, "checkout, check out"},
	{KindCache, "cache, caches, cached, caching, ccache, sccache"},
	{KindUpload, "upload, uploads, uploading, artifact, artifacts, testflight"},
	{KindSetup, "setup, set up, toolchain, mise action, initialize containers"},
	{KindInstall, "install, installs, installing, dependencies, deps, npm ci, npm i, mod download, dotnet restore, apt get, yarn $, pnpm $"},
	{KindLint, "lint, linter, linters, linting, vet, format, formatting, fmt, gofmt, gofumpt, prettier, biome, clippy, rubocop, ruff, flake8, mypy, semgrep, codeql, govulncheck, vulnerabilities, gitleaks, trivy, audit, scan, licence, licences, license, licenses"},
	{KindTest, "test, testing, gotestsum, junit, phpunit, jest, mocha, karma, rspec, cypress, playwright, e2e, race, shard, shards, suite, suites, specs, coverage, bench, benchmark, benchmarks, measure, lighthouse, lhci"},
	{KindBuild, "build, builds, building, compile, compiling, make, cmake, assemble, webpack"},
	{KindLint, "check, checks, typecheck, shellcheck, tsc, gate, gates, analyze, analysis"},
	{KindInstall, "packages, modules"},
}

var ruleOf = func() map[string]int {
	out := map[string]int{}
	for i, r := range kindRules {
		for _, w := range strings.Split(r.words, ", ") {
			if _, taken := out[w]; !taken {
				out[w] = i
			}
		}
	}
	return out
}()

// StepKind classifies a step by the whole words of its name, options left out. The first rule wins: what uploads the results of a test is an upload.
// "Set up job" and "Complete job" belong to GitHub and are other.
func StepKind(name string) string {
	if n := strings.TrimSpace(name); strings.EqualFold(n, "set up job") || strings.EqualFold(n, "complete job") {
		return KindOther
	}
	best, last := len(kindRules), nameStart
	for _, w := range append(stepWords(name), nameEnd) {
		if i, ok := ruleOf[w]; ok {
			best = min(best, i)
		}
		if i, ok := ruleOf[last+" "+w]; ok {
			best = min(best, i)
		}
		last = w
	}
	if best == len(kindRules) {
		return KindOther
	}
	return kindRules[best].kind
}

func stepWords(name string) []string {
	out := make([]string, 0, 16)
	for field := range strings.FieldsSeq(name) {
		if strings.HasPrefix(field, "-") {
			continue
		}
		for part := range strings.FieldsFuncSeq(field, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			out = appendWords(out, part)
		}
	}
	return out
}

func appendWords(out []string, part string) []string {
	start, lower := 0, false
	first := true
	for i, r := range part {
		if first && unicode.IsUpper(r) {
			break
		}
		first = false
		if lower && unicode.IsUpper(r) {
			out = append(out, oneWord(part[start:i]))
			start = i
		}
		lower = unicode.IsLower(r)
	}
	return append(out, oneWord(part[start:]))
}

var notTests = map[string]bool{"latest": true, "fastest": true, "greatest": true, "shortest": true, "lightest": true, "attest": true, "contest": true}

func oneWord(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.HasSuffix(s, "lint"):
		return "lint"
	case (strings.HasSuffix(s, "test") || strings.HasSuffix(s, "tests")) && !notTests[s]:
		return "test"
	}
	return s
}
