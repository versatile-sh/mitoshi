package governance

import (
	"cmp"
	"encoding/json"
	"net/http"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const docsBase = "https://github.com/versatile-sh/mitoshi/blob/main/docs/"

var (
	buildVersion    string
	buildCommit     string
	buildProvenance string
	embeddedSBOM    []byte
)

type licenseCount struct {
	License string `json:"license"`
	Count   int    `json:"count"`
}

type sbomSummary struct {
	Embedded   bool           `json:"embedded"`
	Format     string         `json:"format,omitempty"`
	Components int            `json:"components"`
	Licenses   []licenseCount `json:"licenses"`
	Unlicensed int            `json:"unlicensed"`
	Note       string         `json:"note,omitempty"`
}

type provenanceStatus struct {
	Status string `json:"status"`
	Ref    string `json:"ref,omitempty"`
	Note   string `json:"note"`
}

type moduleRef struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

type dependencyPolicy struct {
	Licenses    []string    `json:"licenses_allowed"`
	Copyleft    string      `json:"copyleft"`
	Preference  string      `json:"preference"`
	ReviewedDoc string      `json:"reviewed_doc"`
	Modules     int         `json:"modules"`
	Direct      []moduleRef `json:"direct"`
}

type docLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Version is the version of this binary: the one of its release, or the one the Go tool recorded.
func Version() string {
	if bi, ok := debug.ReadBuildInfo(); ok && buildVersion == "" && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return cmp.Or(buildVersion, "unknown")
}

// ComplianceView is the compliance document.
type ComplianceView struct {
	Version      string           `json:"version"`
	Commit       string           `json:"commit"`
	Dirty        bool             `json:"dirty"`
	GoVersion    string           `json:"go_version"`
	Provenance   provenanceStatus `json:"provenance"`
	SBOM         sbomSummary      `json:"sbom"`
	Dependencies dependencyPolicy `json:"dependencies"`
	Links        []docLink        `json:"links"`
}

func complianceLinks() []docLink {
	return []docLink{
		{"Verify a release", docsBase + "VERIFY.md"},
		{"Security homologation checklist", docsBase + "SECURITY-HOMOLOGATION.md"},
		{"Security model", docsBase + "SECURITY-MODEL.md"},
		{"Direct dependency review", docsBase + "DEPENDENCIES.md"},
		{"Governance: audit, retention, policy", docsBase + "GOVERNANCE.md"},
	}
}

func buildSetting(bi *debug.BuildInfo, key string) string {
	if bi == nil {
		return ""
	}
	for _, s := range bi.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}

func summarizeSBOM(raw []byte) sbomSummary {
	if len(raw) == 0 {
		return sbomSummary{Licenses: []licenseCount{}, Note: "not embedded in dev builds"}
	}
	var doc struct {
		BOMFormat  string `json:"bomFormat"`
		SPDXID     string `json:"SPDXID"`
		Components []struct {
			Licenses []struct {
				License struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"license"`
				Expression string `json:"expression"`
			} `json:"licenses"`
		} `json:"components"`
		Packages []struct {
			Declared string `json:"licenseDeclared"`
		} `json:"packages"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return sbomSummary{Licenses: []licenseCount{}, Note: "embedded SBOM is not readable"}
	}
	out := sbomSummary{Embedded: true, Format: "CycloneDX"}
	counts := map[string]int{}
	add := func(names ...string) {
		if len(names) == 0 {
			out.Unlicensed++
		}
		for _, n := range names {
			counts[n]++
		}
	}
	for _, c := range doc.Components {
		var names []string
		for _, l := range c.Licenses {
			switch {
			case l.License.ID != "":
				names = append(names, l.License.ID)
			case l.License.Name != "":
				names = append(names, l.License.Name)
			case l.Expression != "":
				names = append(names, l.Expression)
			}
		}
		add(names...)
	}
	out.Components = len(doc.Components)
	if len(doc.Packages) > 0 && len(doc.Components) == 0 {
		out.Format, out.Components = "SPDX", len(doc.Packages)
		for _, p := range doc.Packages {
			if p.Declared == "" || p.Declared == "NOASSERTION" || p.Declared == "NONE" {
				add()
				continue
			}
			add(p.Declared)
		}
	}
	out.Licenses = make([]licenseCount, 0, len(counts))
	for l, n := range counts {
		out.Licenses = append(out.Licenses, licenseCount{License: l, Count: n})
	}
	sort.Slice(out.Licenses, func(i, j int) bool {
		if out.Licenses[i].Count != out.Licenses[j].Count {
			return out.Licenses[i].Count > out.Licenses[j].Count
		}
		return out.Licenses[i].License < out.Licenses[j].License
	})
	return out
}

func provenanceOf(ref string) provenanceStatus {
	if ref == "" {
		return provenanceStatus{Status: "not_declared", Note: "This build declares no provenance; follow VERIFY.md to verify a release."}
	}
	return provenanceStatus{Status: "declared", Ref: ref, Note: "The release workflow declared this reference; verify the attestation with VERIFY.md."}
}

func buildCompliance(bi *debug.BuildInfo, version, commit, provenance string, sbom []byte) ComplianceView {
	v := ComplianceView{Version: version, Commit: commit, SBOM: summarizeSBOM(sbom), Provenance: provenanceOf(provenance), Links: complianceLinks()}
	v.Dependencies = dependencyPolicy{
		Licenses:    []string{"MIT", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "ISC"},
		Copyleft:    "refused",
		Preference:  "standard library first",
		ReviewedDoc: docsBase + "DEPENDENCIES.md",
		Direct:      []moduleRef{},
	}
	if bi != nil {
		v.GoVersion = bi.GoVersion
		if v.Version == "" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			v.Version = bi.Main.Version
		}
		if v.Commit == "" {
			v.Commit = buildSetting(bi, "vcs.revision")
		}
		v.Dirty = buildSetting(bi, "vcs.modified") == "true"
		v.Dependencies.Modules = len(bi.Deps)
		for _, d := range bi.Deps {
			if strings.HasPrefix(d.Path, "github.com/versatile-sh/") {
				continue
			}
			v.Dependencies.Direct = append(v.Dependencies.Direct, moduleRef{Path: d.Path, Version: d.Version})
		}
	}
	if v.Version == "" {
		v.Version = "dev"
	}
	return v
}

func (s *Handlers) handleCompliance(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminGate(w, r, rbac.ActionAdminAudit); !ok {
		return
	}
	bi, _ := debug.ReadBuildInfo()
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, buildCompliance(bi, buildVersion, buildCommit, buildProvenance, embeddedSBOM))
}
