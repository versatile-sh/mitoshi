// Command vex writes the OpenVEX document of a mitoshi release from the assessments a maintainer reviewed and from what the
// scanners found, and refuses a finding that nobody assessed.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	product  = "pkg:github/versatile-sh/mitoshi@v"
	releases = "https://github.com/versatile-sh/mitoshi/releases/download/v"
	tooling  = "https://github.com/versatile-sh/mitoshi/tree/main/tools/release/vex"
	maxInput = 32 << 20
)

var (
	versionForm = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
	reasons     = []string{
		"component_not_present", "vulnerable_code_not_present", "vulnerable_code_not_in_execute_path",
		"vulnerable_code_cannot_be_controlled_by_adversary", "inline_mitigations_already_exist",
	}
)

type assessment struct {
	ID            string   `json:"id"`
	URL           string   `json:"url"`
	Aliases       []string `json:"aliases"`
	Component     string   `json:"component"`
	Versions      []string `json:"component_versions"`
	Status        string   `json:"status"`
	Justification string   `json:"justification"`
	Impact        string   `json:"impact"`
	Action        string   `json:"action"`
	Evidence      string   `json:"evidence"`
	Reviewed      string   `json:"reviewed"`
}

type vulnerability struct {
	ID          string   `json:"@id,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Aliases     []string `json:"aliases,omitempty"`
}

type component struct {
	ID string `json:"@id"`
}

type subject struct {
	ID            string      `json:"@id"`
	Subcomponents []component `json:"subcomponents,omitempty"`
}

type statement struct {
	Vulnerability vulnerability `json:"vulnerability"`
	Products      []subject     `json:"products"`
	Status        string        `json:"status"`
	Notes         string        `json:"status_notes,omitempty"`
	Justification string        `json:"justification,omitempty"`
	Impact        string        `json:"impact_statement,omitempty"`
	Action        string        `json:"action_statement,omitempty"`
}

type document struct {
	Context     string      `json:"@context"`
	ID          string      `json:"@id"`
	Author      string      `json:"author"`
	Role        string      `json:"role"`
	Timestamp   string      `json:"timestamp"`
	LastUpdated string      `json:"last_updated,omitempty"`
	Version     int         `json:"version"`
	Tooling     string      `json:"tooling"`
	Statements  []statement `json:"statements"`
}

type finding struct {
	names         []string
	link          string
	description   string
	component     string
	version       string
	justification string
}

type options struct {
	version, assessments, out string
	sboms, found              []string
	epoch, updated            int64
	revision                  int
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "vex:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	var o options
	set := flag.NewFlagSet("vex", flag.ContinueOnError)
	set.StringVar(&o.version, "version", "", "release version without the v")
	set.StringVar(&o.assessments, "assessments", "tools/release/vex/assessments.json", "the reviewed assessments")
	set.StringVar(&o.out, "out", "", "folder that receives mitoshi_<version>.openvex.json")
	set.Int64Var(&o.epoch, "epoch", 0, "time of the first revision in Unix seconds, the tag commit time for a reproducible document")
	set.IntVar(&o.revision, "revision", 1, "revision of the document; a later one also needs -updated")
	set.Int64Var(&o.updated, "updated", 0, "time of this revision in Unix seconds, when it is not the first")
	set.Func("sbom", "a CycloneDX document of the release; repeat for each", func(v string) error { o.sboms = append(o.sboms, v); return nil })
	set.Func("found", "what govulncheck -format openvex or osv-scanner --format json wrote; repeat for each", func(v string) error { o.found = append(o.found, v); return nil })
	if err := set.Parse(args); err != nil {
		return err
	}
	if !versionForm.MatchString(o.version) || o.out == "" || o.epoch <= 0 || len(o.sboms) == 0 || set.NArg() > 0 {
		return errors.New("needs -version X.Y.Z, -epoch, -out and one -sbom or more")
	}
	if o.revision < 1 || (o.revision > 1) != (o.updated > o.epoch) {
		return errors.New("a revision after the first needs -updated later than -epoch, and only that one takes it")
	}
	shipped, err := inventory(o.sboms)
	if err != nil {
		return err
	}
	reviewed, err := loadAssessments(o.assessments)
	if err != nil {
		return err
	}
	statements, skipped := assessed(reviewed, shipped, o.version)
	for _, line := range skipped {
		fmt.Fprintln(stdout, line)
	}
	more, err := scanned(o.found, reviewed, shipped, o.version)
	if err != nil {
		return err
	}
	statements = append(statements, more...)
	if len(statements) == 0 {
		fmt.Fprintf(stdout, "no finding and no assessment concerns %s: no document is needed\n", o.version)
		return nil
	}
	return write(o, statements, stdout)
}

func readJSON(path string, into any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxInput+1))
	if err != nil {
		return err
	}
	if len(body) > maxInput {
		return fmt.Errorf("%s is larger than %d bytes", path, maxInput)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func splitPURL(purl string) (string, string) {
	name, version, _ := strings.Cut(purl, "?")
	if at := strings.LastIndex(name, "@"); at > strings.LastIndex(name, "/") {
		name, version = name[:at], name[at+1:]
	}
	if plain, err := url.PathUnescape(name); err == nil {
		name = plain
	}
	return name, plainVersion(version)
}

func plainVersion(v string) string {
	return strings.TrimPrefix(strings.TrimPrefix(v, "go"), "v")
}

func inventory(files []string) (map[string]map[string]string, error) {
	shipped := map[string]map[string]string{}
	for _, file := range files {
		var doc struct {
			Components []struct {
				PURL string `json:"purl"`
			} `json:"components"`
		}
		if err := readJSON(file, &doc); err != nil {
			return nil, err
		}
		if len(doc.Components) == 0 {
			return nil, fmt.Errorf("%s lists no component", file)
		}
		for _, c := range doc.Components {
			name, version := splitPURL(c.PURL)
			if name == "" {
				continue
			}
			if shipped[name] == nil {
				shipped[name] = map[string]string{}
			}
			shipped[name][version] = c.PURL
		}
	}
	return shipped, nil
}

func loadAssessments(path string) ([]assessment, error) {
	var file struct {
		Assessments []assessment `json:"assessments"`
	}
	if err := readJSON(path, &file); err != nil {
		return nil, err
	}
	for i, a := range file.Assessments {
		if err := a.check(); err != nil {
			return nil, fmt.Errorf("%s: assessment %d (%s): %w", path, i+1, a.ID, err)
		}
	}
	return file.Assessments, nil
}

func (a assessment) check() error {
	if a.ID == "" || a.Component == "" || len(a.Versions) == 0 || a.Evidence == "" {
		return errors.New("needs id, component, component_versions and evidence")
	}
	if name, version := splitPURL(a.Component); !strings.HasPrefix(name, "pkg:") || version != "" {
		return errors.New("component is a package URL without a version")
	}
	if u, err := url.Parse(a.URL); err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("url is the https address of the advisory")
	}
	if _, err := time.Parse(time.DateOnly, a.Reviewed); err != nil {
		return errors.New("reviewed is the date of the review, as YYYY-MM-DD")
	}
	switch a.Status {
	case "not_affected":
		if !slices.Contains(reasons, a.Justification) || a.Impact == "" {
			return fmt.Errorf("not_affected needs impact and a justification, one of %s", strings.Join(reasons, ", "))
		}
	case "affected":
		if a.Action == "" {
			return errors.New("affected needs action: what a person who runs this release does")
		}
	case "fixed", "under_investigation":
	default:
		return fmt.Errorf("status %q is not one of not_affected, affected, fixed, under_investigation", a.Status)
	}
	return nil
}

func (a assessment) names() []string {
	return append([]string{a.ID}, a.Aliases...)
}

func (a assessment) covers(version string) bool {
	return slices.ContainsFunc(a.Versions, func(v string) bool { return plainVersion(v) == version })
}

func about(version, purl string) []subject {
	return []subject{{ID: product + version, Subcomponents: []component{{ID: purl}}}}
}

func assessed(reviewed []assessment, shipped map[string]map[string]string, version string) ([]statement, []string) {
	var statements []statement
	var skipped []string
	for _, a := range reviewed {
		name, _ := splitPURL(a.Component)
		applies := false
		for v, purl := range shipped[name] {
			if !a.covers(v) {
				continue
			}
			applies = true
			statements = append(statements, statement{
				Vulnerability: vulnerability{ID: a.URL, Name: a.ID, Aliases: a.Aliases},
				Products:      about(version, purl), Status: a.Status, Notes: a.Evidence + " Reviewed " + a.Reviewed + ".",
				Justification: a.Justification, Impact: a.Impact, Action: a.Action,
			})
		}
		if !applies {
			skipped = append(skipped, fmt.Sprintf("%s does not concern %s: %s is not in it at a version that was assessed", a.ID, version, a.Component))
		}
	}
	return statements, skipped
}

func scanned(files []string, reviewed []assessment, shipped map[string]map[string]string, version string) ([]statement, error) {
	var statements []statement
	var open []string
	for _, file := range files {
		found, err := findings(file)
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			known := slices.ContainsFunc(reviewed, func(a assessment) bool {
				name, _ := splitPURL(a.Component)
				return name == f.component && a.covers(f.version) && slices.ContainsFunc(a.names(), func(id string) bool { return slices.Contains(f.names, id) })
			})
			purl := shipped[f.component][f.version]
			switch {
			case known:
			case purl == "":
				open = append(open, fmt.Sprintf("%s in %s@%s, which the inventories do not list", f.names[0], f.component, f.version))
			case f.justification == "":
				open = append(open, fmt.Sprintf("%s in %s@%s", f.names[0], f.component, f.version))
			default:
				statements = append(statements, statement{
					Vulnerability: vulnerability{ID: f.link, Name: f.names[0], Description: f.description, Aliases: f.names[1:]},
					Products:      about(version, purl), Status: "not_affected", Justification: f.justification,
					Impact: "The vulnerable code is not called.", Notes: "From the call graph of this release, by govulncheck.",
				})
			}
		}
	}
	if len(open) > 0 {
		return nil, fmt.Errorf("%d findings without an assessment, add each to assessments.json:\n  %s", len(open), strings.Join(open, "\n  "))
	}
	return statements, nil
}

func findings(file string) ([]finding, error) {
	var doc struct {
		Context    string      `json:"@context"`
		Statements []statement `json:"statements"`
		Results    []struct {
			Packages []struct {
				Package struct {
					Name      string `json:"name"`
					Version   string `json:"version"`
					Ecosystem string `json:"ecosystem"`
				} `json:"package"`
				Vulnerabilities []struct {
					ID      string   `json:"id"`
					Aliases []string `json:"aliases"`
				} `json:"vulnerabilities"`
			} `json:"packages"`
		} `json:"results"`
	}
	if err := readJSON(file, &doc); err != nil {
		return nil, err
	}
	if doc.Context == "" && doc.Results == nil {
		return nil, fmt.Errorf("%s is neither an OpenVEX document nor a report of osv-scanner", file)
	}
	var out []finding
	for _, s := range doc.Statements {
		for _, p := range s.Products {
			for _, c := range p.Subcomponents {
				name, version := splitPURL(c.ID)
				f := finding{names: append([]string{s.Vulnerability.Name}, s.Vulnerability.Aliases...), link: s.Vulnerability.ID, description: s.Vulnerability.Description, component: name, version: version}
				if s.Status == "not_affected" && slices.Contains(reasons, s.Justification) {
					f.justification = s.Justification
				}
				out = append(out, f)
			}
		}
	}
	for _, r := range doc.Results {
		for _, p := range r.Packages {
			kind := map[string]string{"Go": "pkg:golang/", "npm": "pkg:npm/"}[p.Package.Ecosystem]
			for _, v := range p.Vulnerabilities {
				out = append(out, finding{names: append([]string{v.ID}, v.Aliases...), component: kind + p.Package.Name, version: plainVersion(p.Package.Version)})
			}
		}
	}
	return out, nil
}

func write(o options, statements []statement, stdout io.Writer) error {
	slices.SortFunc(statements, func(a, b statement) int {
		return strings.Compare(a.Vulnerability.Name+a.Products[0].Subcomponents[0].ID, b.Vulnerability.Name+b.Products[0].Subcomponents[0].ID)
	})
	name := "mitoshi_" + o.version + ".openvex.json"
	doc := document{
		Context: "https://openvex.dev/ns/v0.2.0", ID: releases + o.version + "/" + name,
		Author: "versatile.sh", Role: "Vendor", Version: o.revision, Tooling: tooling,
		Timestamp: time.Unix(o.epoch, 0).UTC().Format(time.RFC3339), Statements: statements,
	}
	if o.revision > 1 {
		doc.LastUpdated = time.Unix(o.updated, 0).UTC().Format(time.RFC3339)
	}
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(o.out, name), body.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "%s: %d statements, revision %d\n", name, len(statements), o.revision)
	return nil
}
