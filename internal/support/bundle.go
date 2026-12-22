// Package support writes the file a person sends when they ask for help: how a team server is built, configured and doing,
// without a secret and without a name or an address that its owner chose.
package support

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

const (
	stateOK      = "ok"
	stateProblem = "problem"
	stateSkipped = "left out"
)

// ErrSecret reports that a part held a value that is known to be secret, so no bundle was written.
var ErrSecret = errors.New("support: a part of the bundle held a secret")

// Input is what a bundle is made from; a part whose source is empty is left out, and the bundle says so.
type Input struct {
	Version    string
	Config     any
	ConfigErr  error
	SecretsErr error
	Environ    []string
	Database   string
	Tables     []string
	Needed     []string
	Optional   []string
	Address    string
	Token      string
	Log        io.Reader
	Now        time.Time
}

// Check is one line of the summary: what was looked at, how it is and what was found.
type Check struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Found string `json:"found,omitempty"`
}

type part struct {
	name, about string
	body        []byte
}

type collector struct {
	in     Input
	names  map[string]bool
	parts  []part
	checks []Check
}

// Write collects a bundle and writes it to w as a ZIP archive. It writes nothing when a value that is known to be secret is in it.
func Write(ctx context.Context, w io.Writer, in Input) ([]Check, error) {
	c := &collector{in: in, names: map[string]bool{}}
	if in.Config != nil {
		c.names = namesOf(in.Config)
	}
	c.about()
	c.config()
	c.database(ctx)
	c.server(ctx)
	c.log()
	c.json("checks.json", "What was looked at, and how it is.", c.checks)
	if err := c.refuseSecrets(); err != nil {
		return nil, err
	}
	return c.checks, c.archive(w)
}

func (c *collector) check(name, state, found string) {
	c.checks = append(c.checks, Check{Name: name, State: state, Found: found})
}

func (c *collector) failed(name string, err error) {
	c.check(name, stateProblem, sentence(err.Error(), false, c.names))
}

func (c *collector) add(name, about string, body []byte) {
	c.parts = append(c.parts, part{name: name, about: about, body: body})
}

func (c *collector) json(name, about string, v any) {
	var body bytes.Buffer
	enc := json.NewEncoder(&body)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		c.failed(name, err)
		return
	}
	c.add(name, about, body.Bytes())
}

func (c *collector) about() {
	about := map[string]any{
		"created": c.in.Now.UTC().Format(time.RFC3339), "version": c.in.Version, "go": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH,
		"cpus": runtime.NumCPU(), "threads": runtime.GOMAXPROCS(0), "container": inContainer(c.in.Environ),
	}
	for name, file := range map[string]string{"cgroup_memory_max": "/sys/fs/cgroup/memory.max", "cgroup_cpu_max": "/sys/fs/cgroup/cpu.max"} {
		if text, err := os.ReadFile(file); err == nil {
			about[name] = strings.TrimSpace(string(text))
		}
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		modules := map[string]string{}
		for _, m := range info.Deps {
			modules[m.Path] = m.Version
		}
		about["modules"] = modules
	}
	c.json("about.json", "The version, what it is built with, and the machine or container where the command ran.", about)
}

func inContainer(environ []string) bool {
	for _, pair := range environ {
		if strings.HasPrefix(pair, "KUBERNETES_SERVICE_HOST=") {
			return true
		}
	}
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

func (c *collector) config() {
	if c.in.ConfigErr != nil {
		c.failed("configuration", c.in.ConfigErr)
	} else {
		c.check("configuration", stateOK, "")
	}
	if c.in.Config == nil {
		c.check("secrets", stateSkipped, "the configuration was not read")
		return
	}
	c.json("config.json", "The settings: switches, numbers and choices as they are. Everything else says only that it is set.", shape("", reflect.ValueOf(c.in.Config)))
	if c.in.SecretsErr != nil {
		c.failed("secrets", c.in.SecretsErr)
		return
	}
	c.check("secrets", stateOK, "every one the configuration names could be read")
}

func (c *collector) refuseSecrets() error {
	for _, secret := range secretsOf(c.in.Config, c.in.Environ) {
		quoted, _ := json.Marshal(secret)
		for _, p := range c.parts {
			if bytes.Contains(p.body, []byte(secret)) || bytes.Contains(p.body, bytes.Trim(quoted, `"`)) {
				return fmt.Errorf("%w: %s; nothing was written, and this is a defect to report without the file", ErrSecret, p.name)
			}
		}
	}
	return nil
}

func (c *collector) readme() []byte {
	var b strings.Builder
	b.WriteString("Support bundle of Mitoshi " + c.in.Version + "\n\n")
	b.WriteString("Read it before you send it. It holds no secret, and no name or address that you chose: a name of a repository, an organization,\n" +
		"a person, a group, a host or a file is left out or replaced by \"" + left + "\". Send it to a maintainer in private, not in a public issue.\n\n")
	for _, p := range c.parts {
		b.WriteString(fmt.Sprintf("%-16s %s\n", p.name, p.about))
	}
	b.WriteString("\n")
	for _, check := range c.checks {
		b.WriteString(strings.TrimRight(fmt.Sprintf("%-16s %-10s %s", check.Name, check.State, check.Found), " ") + "\n")
	}
	return []byte(b.String())
}

func (c *collector) archive(w io.Writer) error {
	z := zip.NewWriter(w)
	for _, p := range append([]part{{name: "README.txt", body: c.readme()}}, c.parts...) {
		f, err := z.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: c.in.Now.UTC()})
		if err != nil {
			return err
		}
		if _, err := f.Write(p.body); err != nil {
			return err
		}
	}
	return z.Close()
}
