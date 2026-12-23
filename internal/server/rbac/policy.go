package rbac

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
)

// Action is one permission a policy can grant on a repository or on the audit log.
type Action string

// Actions known to the policy engine.
const (
	ActionReadRuns      Action = "read_runs"
	ActionReadSamples   Action = "read_samples"
	ActionReadAnalysis  Action = "read_analysis"
	ActionExport        Action = "export"
	ActionAdminAudit    Action = "admin_audit"
	ActionAdminAccess   Action = "admin_access"
	ActionAdminSettings Action = "admin_settings"
	ActionUseAI         Action = "use_ai"
	ActionAdminAI       Action = "admin_ai"
	ActionAdminErasure  Action = "admin_erasure"
	ActionActGitHub     Action = "act_github"

	ActionShareDashboards Action = "share_dashboards"
)

// RoleActions lists the actions each built-in role grants.
var RoleActions = map[string][]Action{
	"viewer":     {ActionReadRuns, ActionReadSamples, ActionReadAnalysis},
	"maintainer": {ActionReadRuns, ActionReadSamples, ActionReadAnalysis, ActionExport, ActionUseAI, ActionActGitHub, ActionShareDashboards},
	"admin":      {ActionReadRuns, ActionReadSamples, ActionReadAnalysis, ActionExport, ActionAdminAudit, ActionAdminAccess, ActionAdminSettings, ActionUseAI, ActionAdminAI, ActionAdminErasure, ActionActGitHub, ActionShareDashboards},
	"auditor":    {ActionAdminAudit},
}

// RolesAllow reports whether any of the built-in roles grants a.
func RolesAllow(roles []string, a Action) bool {
	for _, r := range roles {
		if slices.Contains(RoleActions[r], a) {
			return true
		}
	}
	return false
}

// ValidAction reports whether a is a known action.
func ValidAction(a Action) bool {
	switch a {
	case ActionReadRuns, ActionReadSamples, ActionReadAnalysis, ActionExport, ActionAdminAudit, ActionAdminAccess, ActionAdminSettings, ActionUseAI, ActionAdminAI, ActionAdminErasure, ActionActGitHub, ActionShareDashboards:
		return true
	}
	return false
}

const (
	maxPolicyBytes = 1 << 20
	maxPolicyRules = 500
)

// Subject is the verified identity a decision is made for.
// WithoutGitHub says that no GitHub permission stands behind it: only what a binding opens without an account is left.
type Subject struct {
	Login         string
	Email         string
	Groups        []string
	Claims        map[string]string
	Grants        []Grant
	WithoutGitHub bool
}

// Resource describes a repository by the attributes GitHub reports for it.
type Resource struct {
	Owner      string
	Name       string
	Topics     []string
	Visibility string
	Complete   bool
}

// Decision is the outcome of Decide with the rule that produced it; Via names what read the repository when it was not the person's own GitHub account.
type Decision struct {
	Allow  bool
	Rule   string
	Reason string
	Via    string
}

// SubjectMatch holds the user conditions of a rule; every present field must match, any value of a field may.
type SubjectMatch struct {
	Roles        []string            `json:"roles,omitempty"`
	Groups       []string            `json:"groups,omitempty"`
	NotGroups    []string            `json:"not_groups,omitempty"`
	EmailDomains []string            `json:"email_domains,omitempty"`
	Claims       map[string][]string `json:"claims,omitempty"`
	Logins       []string            `json:"logins,omitempty"`
}

// ResourceMatch holds the repository conditions of a rule; name globs use path.Match syntax.
type ResourceMatch struct {
	Owners     []string `json:"owners,omitempty"`
	Repos      []string `json:"repos,omitempty"`
	Topics     []string `json:"topics,omitempty"`
	Visibility []string `json:"visibility,omitempty"`
}

// Rule allows or denies actions to the subjects and resources it matches.
type Rule struct {
	ID       string        `json:"id"`
	Effect   string        `json:"effect"`
	Subject  SubjectMatch  `json:"subject"`
	Resource ResourceMatch `json:"resource"`
	Actions  []Action      `json:"actions,omitempty"`
}

// Policy is the loaded policy.json: role mapping from IDP groups, ordered rules and optional account links.
type Policy struct {
	Version int                 `json:"version"`
	Roles   map[string][]string `json:"roles"`
	Rules   []Rule              `json:"rules"`
	Links   map[string]string   `json:"links,omitempty"`
}

// LoadPolicy reads and validates the policy file at path.
func LoadPolicy(file string) (*Policy, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("policy: %w", err)
	}
	defer func() { _ = f.Close() }()
	return ParsePolicy(f)
}

// ParsePolicy decodes and validates a policy document; unknown fields are refused.
func ParsePolicy(r io.Reader) (*Policy, error) {
	var p Policy
	dec := json.NewDecoder(io.LimitReader(r, maxPolicyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("policy: %w", err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	p.Normalize()
	return &p, nil
}

// Validate checks the policy rules and returns the first violation.
func (p *Policy) Validate() error {
	if p.Version != 1 {
		return errors.New("policy: version must be 1")
	}
	if len(p.Rules) == 0 || len(p.Rules) > maxPolicyRules {
		return fmt.Errorf("policy: rules must hold 1 to %d entries", maxPolicyRules)
	}
	for role := range p.Roles {
		if _, ok := RoleActions[role]; !ok {
			return fmt.Errorf("policy: unknown role %q", role)
		}
	}
	seen := map[string]bool{}
	for _, r := range p.Rules {
		if err := r.validate(); err != nil {
			return err
		}
		if seen[r.ID] {
			return fmt.Errorf("policy: duplicate rule id %q", r.ID)
		}
		seen[r.ID] = true
	}
	return nil
}

func (r Rule) validate() error {
	if r.ID == "" || len(r.ID) > 100 {
		return errors.New("policy: every rule needs an id of at most 100 characters")
	}
	if r.Effect != "allow" && r.Effect != "deny" {
		return fmt.Errorf("policy: rule %q: effect must be allow or deny", r.ID)
	}
	for _, a := range r.Actions {
		if !ValidAction(a) {
			return fmt.Errorf("policy: rule %q: unknown action %q", r.ID, a)
		}
	}
	for _, role := range r.Subject.Roles {
		if _, ok := RoleActions[role]; !ok {
			return fmt.Errorf("policy: rule %q: unknown role %q", r.ID, role)
		}
	}
	for _, g := range r.Resource.Repos {
		if _, err := path.Match(g, "x"); err != nil {
			return fmt.Errorf("policy: rule %q: bad repos glob %q", r.ID, g)
		}
	}
	for _, v := range r.Resource.Visibility {
		if v != "public" && v != "private" && v != "internal" {
			return fmt.Errorf("policy: rule %q: unknown visibility %q", r.ID, v)
		}
	}
	if r.Effect == "allow" {
		if len(r.Actions) == 0 && len(r.Subject.Roles) == 0 {
			return fmt.Errorf("policy: rule %q: an allow rule needs actions or roles", r.ID)
		}
		if !r.Subject.positive() {
			return fmt.Errorf("policy: rule %q: an allow rule needs roles, groups, email_domains, claims or logins", r.ID)
		}
	}
	return nil
}

func (m SubjectMatch) positive() bool {
	return len(m.Roles) > 0 || len(m.Groups) > 0 || len(m.EmailDomains) > 0 || len(m.Claims) > 0 || len(m.Logins) > 0
}

func topicsOverlap(want, have []string) bool {
	for _, h := range have {
		if slices.Contains(want, strings.ToLower(strings.TrimSpace(h))) {
			return true
		}
	}
	return false
}

// LowerAll returns the input lowercased element by element.
func LowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(strings.TrimSpace(s))
	}
	return out
}

// Normalize lowercases the matcher lists of every rule in place.
func (p *Policy) Normalize() {
	for i := range p.Rules {
		r := &p.Rules[i]
		r.Subject.EmailDomains = LowerAll(r.Subject.EmailDomains)
		r.Subject.Logins = LowerAll(r.Subject.Logins)
		r.Resource.Owners = LowerAll(r.Resource.Owners)
		r.Resource.Repos = LowerAll(r.Resource.Repos)
		r.Resource.Topics = LowerAll(r.Resource.Topics)
		r.Resource.Visibility = LowerAll(r.Resource.Visibility)
	}
	links := map[string]string{}
	for k, v := range p.Links {
		links[strings.ToLower(k)] = strings.ToLower(v)
	}
	p.Links = links
}

// RolesOf maps IDP groups to the roles the policy grants them.
func (p *Policy) RolesOf(groups []string) []string {
	var out []string
	for role, gs := range p.Roles {
		if slices.ContainsFunc(gs, func(g string) bool { return slices.Contains(groups, g) }) {
			out = append(out, role)
		}
	}
	slices.Sort(out)
	return out
}

// Decide answers whether s may do a on r: deny by default, any matching deny rule wins, else any matching allow rule.
func (p *Policy) Decide(s Subject, r Resource, a Action) Decision {
	if p == nil {
		return Decision{Rule: "no-policy", Reason: "no policy loaded"}
	}
	if s.WithoutGitHub && !s.reaches(r, a) {
		return Decision{Rule: RuleWithoutGitHub, Reason: "this needs a GitHub account"}
	}
	if !ValidAction(a) {
		return Decision{Rule: "invalid-action", Reason: "unknown action"}
	}
	roles := p.RolesOf(s.Groups)
	for _, role := range grantRoles(s.Grants, r.Owner, r.Name) {
		if !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}
	allow := ""
	for _, rule := range p.Rules {
		if !rule.covers(a, roles) || !rule.Subject.matches(s, roles, rule.Effect == "deny") || !rule.Resource.matches(r, rule.Effect == "deny") {
			continue
		}
		if rule.Effect == "deny" {
			return Decision{Rule: rule.ID, Reason: "denied by rule"}
		}
		if allow == "" {
			allow = rule.ID
		}
	}
	if allow != "" {
		return Decision{Allow: true, Rule: allow, Reason: "allowed by rule"}
	}
	return Decision{Rule: "default-deny", Reason: "no rule allows this"}
}

func (r Rule) covers(a Action, roles []string) bool {
	if r.Effect == "deny" {
		return len(r.Actions) == 0 || slices.Contains(r.Actions, a)
	}
	if len(r.Actions) > 0 && !slices.Contains(r.Actions, a) {
		return false
	}
	if len(r.Subject.Roles) == 0 {
		return true
	}
	for _, role := range r.Subject.Roles {
		if slices.Contains(roles, role) && slices.Contains(RoleActions[role], a) {
			return true
		}
	}
	return false
}

func (m SubjectMatch) matches(s Subject, roles []string, unknownMatches bool) bool {
	unnamed := unknownMatches && s.WithoutGitHub && s.Login == ""
	if len(m.Roles) > 0 && !slices.ContainsFunc(m.Roles, func(r string) bool { return slices.Contains(roles, r) }) {
		return false
	}
	if len(m.Groups) > 0 && !slices.ContainsFunc(m.Groups, func(g string) bool { return slices.Contains(s.Groups, g) }) {
		return false
	}
	if slices.ContainsFunc(m.NotGroups, func(g string) bool { return slices.Contains(s.Groups, g) }) {
		return false
	}
	if len(m.EmailDomains) > 0 && !slices.Contains(m.EmailDomains, emailDomain(s.Email)) {
		return false
	}
	if len(m.Logins) > 0 && !unnamed && !slices.Contains(m.Logins, strings.ToLower(s.Login)) {
		return false
	}
	for name, want := range m.Claims {
		if v, ok := s.Claims[name]; !ok || !slices.Contains(want, v) {
			return false
		}
	}
	return true
}

func emailDomain(email string) string {
	i := strings.LastIndexByte(email, '@')
	if i < 1 || i == len(email)-1 {
		return ""
	}
	return strings.ToLower(email[i+1:])
}

func (m ResourceMatch) matches(r Resource, unknownMatches bool) bool {
	owner, name := strings.ToLower(r.Owner), strings.ToLower(r.Name)
	if len(m.Owners) > 0 && !slices.Contains(m.Owners, owner) {
		return false
	}
	if len(m.Repos) > 0 && !slices.ContainsFunc(m.Repos, func(g string) bool { ok, _ := path.Match(g, name); return ok }) {
		return false
	}
	if len(m.Topics) == 0 && len(m.Visibility) == 0 {
		return true
	}
	if !r.Complete {
		return unknownMatches
	}
	if len(m.Topics) > 0 && !topicsOverlap(m.Topics, r.Topics) {
		return false
	}
	return len(m.Visibility) == 0 || slices.Contains(m.Visibility, strings.ToLower(r.Visibility))
}
