package governance

import (
	"runtime/debug"
	"testing"
)

const cdxSample = `{"bomFormat":"CycloneDX","components":[
 {"name":"a","licenses":[{"license":{"id":"MIT"}}]},
 {"name":"b","licenses":[{"license":{"id":"MIT"}}]},
 {"name":"c","licenses":[{"license":{"name":"Custom"}}]},
 {"name":"d","licenses":[{"expression":"MIT OR Apache-2.0"}]},
 {"name":"e"}]}`

func TestSummarizeSBOMCountsComponentsAndLicenses(t *testing.T) {
	t.Parallel()
	s := summarizeSBOM([]byte(cdxSample))
	if !s.Embedded || s.Components != 5 || s.Unlicensed != 1 || len(s.Licenses) != 3 || s.Licenses[0] != (licenseCount{"MIT", 2}) {
		t.Fatalf("summary = %+v", s)
	}
}

func TestSummarizeSBOMAbsentAndBroken(t *testing.T) {
	t.Parallel()
	if s := summarizeSBOM(nil); s.Embedded || s.Note != "not embedded in dev builds" || s.Licenses == nil {
		t.Fatalf("absent = %+v", s)
	}
	if s := summarizeSBOM([]byte("{")); s.Embedded || s.Note == "" {
		t.Fatalf("broken = %+v", s)
	}
}

func TestSummarizeSPDXPackages(t *testing.T) {
	t.Parallel()
	s := summarizeSBOM([]byte(`{"packages":[{"licenseDeclared":"MIT"},{"licenseDeclared":"NOASSERTION"}]}`))
	if s.Format != "SPDX" || s.Components != 2 || s.Unlicensed != 1 {
		t.Fatalf("spdx = %+v", s)
	}
}

func TestBuildComplianceUsesFlagsThenBuildInfo(t *testing.T) {
	t.Parallel()
	bi := &debug.BuildInfo{
		GoVersion: "go1.26", Main: debug.Module{Version: "(devel)"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc123"}, {Key: "vcs.modified", Value: "true"}},
		Deps:     []*debug.Module{{Path: "github.com/jackc/pgx/v5", Version: "v5.13.0"}, {Path: "github.com/versatile-sh/other", Version: "v1"}},
	}
	v := buildCompliance(bi, "", "", "", nil)
	if v.Version != "dev" || v.Commit != "abc123" || !v.Dirty || v.Provenance.Status != "not_declared" ||
		v.Dependencies.Modules != 2 || len(v.Dependencies.Direct) != 1 {
		t.Fatalf("view = %+v", v)
	}
	v = buildCompliance(bi, "1.2.3", "feed", "https://example.test/attestation", []byte(cdxSample))
	if v.Version != "1.2.3" || v.Commit != "feed" || v.Provenance.Status != "declared" || !v.SBOM.Embedded {
		t.Fatalf("flagged view = %+v", v)
	}
}
