package settingsapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/secret"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const (
	// SinkVariable starts the name of every variable that a sink made in the page of a team server may use.
	SinkVariable = "MITOSHI_SINK_"

	maxRules     = 100
	maxSinks     = 50
	maxSecret    = 4 << 10
	testPatience = 25 * time.Second
	testRate     = 0.2
	testBurst    = 5
)

var sinkName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// Alerting connects the page of the alerting to this process. Secrets is the folder that keeps an address a person pastes, which only a server on the machine
// of that person has; a sink of any other server names one of the Variables.
type Alerting struct {
	Sinks     *notify.Notifier
	Secrets   string
	Variables func() []string
}

// SinkVariables lists the variables of environ that a sink of a team server may name.
func SinkVariables(environ []string) []string {
	out := []string{}
	for _, kv := range environ {
		if name, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(name, SinkVariable) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

type secretPatch struct {
	Env   string `json:"env"`
	Value string `json:"value"`
}

type sinkPatch struct {
	Type       string       `json:"type"`
	On         []string     `json:"on"`
	Repos      []string     `json:"repos"`
	URL        *secretPatch `json:"url"`
	Secret     *secretPatch `json:"secret"`
	Token      *secretPatch `json:"token"`
	RoutingKey *secretPatch `json:"routing_key"`
}

// Alerting reports what of the rules and the sinks can be changed in the page.
func (c *Ctl) Alerting() settings.Alerting {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := settings.Alerting{Paste: c.h.Alerting.Secrets != "", Folder: c.h.Alerting.Secrets, Variables: []string{}}
	if c.h.Alerting.Variables != nil {
		v.Variables = c.h.Alerting.Variables()
	}
	if reason := c.readOnlyReason(); reason != "" {
		v.RulesReason, v.SinksReason = reason, reason
	}
	if c.db != nil {
		if c.db.managed[settings.KeyDetectors] {
			v.RulesReason = managedReason("rules")
		}
		if c.db.managed[settings.KeySinks] {
			v.SinksReason = managedReason("destinations (sinks)")
		}
	}
	return v
}

func managedReason(what string) string {
	return "the configuration file has " + what + " of its own, so they are changed there"
}

// Deliveries returns the last messages of the sinks of this process, the newest first.
func (c *Ctl) Deliveries() []notify.Delivery { return c.h.Alerting.Sinks.Recent() }

func (c *Ctl) planRules(next *config.Config, patch map[string]*detect.RuleSpec, res *applyResult) {
	if len(patch) == 0 {
		return
	}
	rules := slices.Clone(next.Rules)
	for _, id := range slices.Sorted(maps.Keys(patch)) {
		name := "rules." + id
		i := slices.IndexFunc(rules, func(r detect.RuleSpec) bool { return r.ID == id })
		r := patch[id]
		switch {
		case r == nil && i < 0:
			res.bad(name, "there is no rule with this id")
			continue
		case r == nil:
			rules = slices.Delete(rules, i, i+1)
			next.Disable = setEnabled(next.Disable, id, true)
			delete(next.Thresholds, id)
		default:
			spec := *r
			spec.ID = id
			if _, err := detect.CompileRule(spec); err != nil {
				res.bad(ruleField(name, err), err.Error())
				continue
			}
			if i < 0 {
				rules = append(rules, spec)
			} else {
				rules[i] = spec
			}
		}
		res.changed = append(res.changed, name)
	}
	if len(rules) > maxRules {
		res.bad("rules", fmt.Sprintf("at most %d rules", maxRules))
		return
	}
	if len(res.errs) > 0 {
		return
	}
	with, err := next.WithRules(rules)
	var bad *config.RuleError
	switch {
	case errors.As(err, &bad):
		res.bad(ruleField("rules."+bad.ID, bad.Err), bad.Err.Error())
	case err != nil:
		res.bad("rules", err.Error())
	default:
		*next = *with
	}
}

func ruleField(name string, err error) string {
	var f *detect.FieldError
	if errors.As(err, &f) {
		return name + "." + f.Field
	}
	return name
}

type sinkFiles struct {
	dir       string
	made, old []string
	kept      map[string]bool
}

func (f *sinkFiles) settle(saved bool) {
	if f == nil {
		return
	}
	drop := f.made
	if saved {
		drop = f.old
	}
	for _, p := range drop {
		if filepath.Dir(p) == f.dir && !(saved && f.kept[p]) {
			_ = os.Remove(p)
		}
	}
}

func filesOf(sinks []notify.Spec, dir string) []string {
	var out []string
	for _, s := range sinks {
		at := s.In(dir)
		for _, p := range []string{at.URLFile, at.SecretFile, at.TokenFile, at.RoutingKeyFile} {
			if p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func (f *sinkFiles) keep(sink, field, value string) (string, error) {
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return "", errors.New("the folder for secrets could not be made")
	}
	var id [4]byte
	_, _ = rand.Read(id[:])
	path := filepath.Join(f.dir, sink+"-"+field+"-"+hex.EncodeToString(id[:]))
	w, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", errors.New("the secret could not be kept")
	}
	f.made = append(f.made, path)
	_, err = w.WriteString(value + "\n")
	if err = errors.Join(err, w.Sync(), w.Close()); err != nil {
		return "", errors.New("the secret could not be kept")
	}
	return path, nil
}

func (c *Ctl) planSinks(next *config.Config, patch map[string]*sinkPatch, res *applyResult) *sinkFiles {
	if len(patch) == 0 {
		return nil
	}
	dir := next.Dir()
	if dir == "" {
		dir = filepath.Dir(c.filePath())
	}
	files := &sinkFiles{dir: c.h.Alerting.Secrets, old: filesOf(next.Sinks, dir), kept: map[string]bool{}}
	sinks := slices.Clone(next.Sinks)
	labels := make([]string, len(sinks))
	for i, s := range sinks {
		labels[i] = s.Label(i)
	}
	for _, name := range slices.Sorted(maps.Keys(patch)) {
		at := "sinks." + name
		i := slices.Index(labels, name)
		p := patch[name]
		switch {
		case p == nil && i < 0:
			res.bad(at, "there is no destination with this name")
			continue
		case p == nil:
			sinks, labels = slices.Delete(sinks, i, i+1), slices.Delete(labels, i, i+1)
			res.changed = append(res.changed, at)
			continue
		case i < 0 && !sinkName.MatchString(name):
			res.bad(at+".name", "the name has 1 to 40 small letters, digits or dashes")
			continue
		}
		was := notify.Spec{}
		if i >= 0 {
			was = sinks[i]
		}
		spec, ok := c.sinkOf(name, at, dir, was, p, files, res)
		if !ok {
			continue
		}
		if i < 0 {
			sinks, labels = append(sinks, spec), append(labels, name)
		} else {
			sinks[i] = spec
		}
		res.changed = append(res.changed, at)
	}
	if len(sinks) > maxSinks {
		res.bad("sinks", fmt.Sprintf("at most %d destinations", maxSinks))
	}
	next.Sinks = sinks
	for _, p := range filesOf(sinks, dir) {
		files.kept[p] = true
	}
	return files
}

func (c *Ctl) sinkOf(name, at, dir string, was notify.Spec, p *sinkPatch, files *sinkFiles, res *applyResult) (notify.Spec, bool) {
	if !slices.Contains(notify.Types(), p.Type) {
		res.bad(at+".type", "is one of "+strings.Join(notify.Types(), ", "))
		return was, false
	}
	n := len(res.errs)
	spec := notify.Spec{Name: name, Type: p.Type, On: p.On, Repos: p.Repos}
	if err := notify.CheckEvents(p.On); err != nil {
		res.bad(at+".on", err.Error())
	}
	if len(p.On) == 0 {
		res.bad(at+".on", "pick at least one event")
	}
	if err := notify.CheckRepos(p.Repos); err != nil {
		res.bad(at+".repos", err.Error())
	}
	same := was.Type == p.Type
	for _, f := range []struct {
		key       string
		patch     *secretPatch
		env, file *string
		was       secret.Ref
	}{
		{"url", p.URL, &spec.URLEnv, &spec.URLFile, secret.Ref{Env: was.URLEnv, File: was.URLFile}},
		{"secret", p.Secret, &spec.SecretEnv, &spec.SecretFile, secret.Ref{Env: was.SecretEnv, File: was.SecretFile}},
		{"token", p.Token, &spec.TokenEnv, &spec.TokenFile, secret.Ref{Env: was.TokenEnv, File: was.TokenFile}},
		{"routing_key", p.RoutingKey, &spec.RoutingKeyEnv, &spec.RoutingKeyFile, secret.Ref{Env: was.RoutingKeyEnv, File: was.RoutingKeyFile}},
	} {
		if f.patch == nil {
			if same {
				*f.env, *f.file = f.was.Env, f.was.File
			}
			continue
		}
		ref, err := c.secretOf(name, f.key, *f.patch, files)
		if err == nil && ref.Set() {
			_, err = ref.Read(c.getenv)
		}
		if err != nil {
			res.bad(at+"."+f.key, err.Error())
			continue
		}
		*f.env, *f.file = ref.Env, relativeTo(dir, ref.File)
	}
	if len(res.errs) > n {
		return spec, false
	}
	if err := spec.Validate(); err != nil {
		res.bad(at, err.Error())
		return spec, false
	}
	if err := spec.In(dir).Ready(c.getenv); errors.Is(err, notify.ErrUnsigned) {
		res.bad(at+".secret", unsignedText(spec))
		return spec, false
	} else if err != nil {
		res.bad(at+".url", err.Error())
		return spec, false
	}
	return spec, true
}

func unsignedText(s notify.Spec) string {
	if s.URLEnv != "" {
		return "is needed to sign the messages: name its variable, or set " + s.URLEnv + "_SECRET where the server runs"
	}
	return "is needed to sign the messages"
}

func (c *Ctl) getenv(name string) string {
	if c.h.Env == nil {
		return ""
	}
	return c.h.Env(name)
}

func relativeTo(dir, path string) string {
	if path == "" {
		return ""
	}
	if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return path
}

func (c *Ctl) secretOf(sink, field string, p secretPatch, files *sinkFiles) (secret.Ref, error) {
	value := strings.TrimSpace(p.Value)
	switch {
	case value != "" && p.Env != "":
		return secret.Ref{}, errors.New("name a variable or paste the value, not both")
	case value != "" && files.dir == "":
		return secret.Ref{}, errors.New("this server does not keep secrets: put the value in a variable that starts with " + SinkVariable + " and name it")
	case len(value) > maxSecret || strings.ContainsAny(value, "\n\r\x00"):
		return secret.Ref{}, errors.New("the value is one line of at most " + strconv.Itoa(maxSecret) + " bytes")
	case value != "" && field == "url":
		if err := notify.CheckURL(value); err != nil {
			return secret.Ref{}, errors.New("the address " + err.Error())
		}
	}
	if value != "" {
		path, err := files.keep(sink, field, value)
		return secret.Ref{File: path}, err
	}
	ref := secret.Ref{Env: p.Env}
	if err := ref.Check(field); err != nil {
		return secret.Ref{}, errors.New("a variable has capital letters, digits and underscores in its name")
	}
	if p.Env != "" && files.dir == "" && !strings.HasPrefix(p.Env, SinkVariable) {
		return secret.Ref{}, errors.New("the variable of a destination that is made here starts with " + SinkVariable)
	}
	return ref, nil
}

func (s *Handlers) handleSinkTest(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	if !s.testLimit.Allow(actor) {
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "that was a lot of test messages; wait a moment")
		return
	}
	name := r.PathValue("name")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), testPatience)
	defer cancel()
	d, err := s.Ctl.h.Alerting.Sinks.Test(ctx, name)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "there is no destination with this name")
		return
	}
	if !s.G.Required(w, r, ctx, actor, "settings.sink.test", name, "outcome="+d.Outcome+" status="+strconv.Itoa(d.Status)) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}
