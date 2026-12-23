// Command bigfleet runs Mitoshi for an invented company of any size: it simulates the repositories, stands in for GitHub and starts the server on a filled store.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type options struct {
	Repos   int       `json:"repos"`
	Days    int       `json:"days"`
	Seed    uint64    `json:"seed"`
	At      time.Time `json:"at"`
	Store   string    `json:"store"`
	History bool      `json:"history"`

	dir     string
	addr    string
	github  string
	latency time.Duration
	pin     bool
	serve   bool
	rest    []string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := start(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "bigfleet:", err)
		os.Exit(1)
	}
}

func read(args []string, stderr io.Writer) (options, error) {
	var o options
	at := ""
	fs := flag.NewFlagSet("bigfleet", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.IntVar(&o.Repos, "repos", 1000, "how many repositories the company has")
	fs.IntVar(&o.Days, "days", 90, "how many days of runs it has")
	fs.Uint64Var(&o.Seed, "seed", 1, "another number makes another company")
	fs.StringVar(&at, "at", "", "the moment of the newest run, as an RFC 3339 `time` (default now)")
	fs.StringVar(&o.dir, "dir", "", "`folder` of the store and of the state of the server (default a folder of your cache, by size)")
	fs.StringVar(&o.Store, "store", "", "store of the server, a file:, memory or postgres:// `place` (default file: in the folder)")
	fs.BoolVar(&o.History, "history", true, "also store every run of the past days, not only the newest 30 of each repository")
	fs.StringVar(&o.addr, "addr", "127.0.0.1:0", "`address` of the server")
	fs.StringVar(&o.github, "github", "127.0.0.1:0", "`address` of the stand-in for GitHub")
	fs.DurationVar(&o.latency, "latency", 0, "how long the stand-in waits before each answer")
	fs.BoolVar(&o.pin, "pin", false, "name every repository to the server instead of letting it find them")
	fs.BoolVar(&o.serve, "serve", true, "start the server; with --serve=false the command that starts it is printed")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	o.rest = fs.Args()
	if o.Repos < 1 || o.Repos > idRepos || o.Days < 1 {
		return o, fmt.Errorf("--repos takes 1 to %d and --days at least 1", idRepos)
	}
	o.At = time.Now().UTC().Truncate(time.Second)
	if at != "" {
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return o, errors.New("--at takes an RFC 3339 time")
		}
		o.At = t.UTC()
	}
	if o.dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return o, err
		}
		o.dir = filepath.Join(cache, "mitoshi-bigfleet", strconv.Itoa(o.Repos))
	}
	dir, err := filepath.Abs(o.dir)
	o.dir = dir
	return o, err
}

func (o *options) place() string {
	return cmp.Or(o.Store, "file:"+filepath.Join(o.dir, "store"))
}

func start(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	o, err := read(args, stderr)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(o.dir, "run"), 0o700); err != nil {
		return err
	}
	filled, err := o.recall()
	if err != nil {
		return err
	}
	c := newCompany(o.Repos, o.Days, o.Seed, o.At)
	fmt.Fprintln(stdout, c.describe(o.At))
	if !filled {
		if err := o.fill(ctx, c); err != nil {
			return err
		}
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", o.github)
	if err != nil {
		return err
	}
	hub := &http.Server{Handler: newStandIn(c, time.Now, o.latency).handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = hub.Serve(ln) }()
	defer func() { _ = hub.Close() }()
	return o.start(ctx, c, "http://"+ln.Addr().String(), stdout, stderr)
}

func (o *options) marker() string { return filepath.Join(o.dir, "sample.json") }

func (o *options) recall() (bool, error) {
	raw, err := os.ReadFile(o.marker())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	var was options
	if err == nil {
		err = json.Unmarshal(raw, &was)
	}
	if err != nil {
		return false, err
	}
	if was.Repos != o.Repos || was.Days != o.Days || was.Seed != o.Seed || was.Store != o.Store || was.History != o.History {
		return false, fmt.Errorf("%s holds another sample; name another folder with --dir, or remove it", o.dir)
	}
	o.At = was.At
	return o.Store != "memory", nil
}

func (o *options) fill(ctx context.Context, c *company) error {
	if o.Store != "memory" {
		st, err := store.Open(o.place())
		if err != nil {
			return err
		}
		err = fill(ctx, st, newStandIn(c, func() time.Time { return o.At }, 0), o.History)
		if err = errors.Join(err, st.Close()); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return os.WriteFile(o.marker(), raw, 0o600)
}

func (o *options) start(ctx context.Context, c *company, api string, stdout, stderr io.Writer) error {
	env := map[string]string{"MITOSHI_TOKEN": "a-token-of-nobody", "XDG_STATE_HOME": filepath.Join(o.dir, "state"), "XDG_RUNTIME_DIR": filepath.Join(o.dir, "run")}
	args := []string{"--open=false", "--api-url", api, "--addr", o.addr, "--store", o.place()}
	if o.pin {
		args = append(args, "--discover=false")
		for _, r := range c.repos {
			args = append(args, "--repo", r.full())
		}
	}
	args = append(args, o.rest...)
	if !o.serve {
		fmt.Fprintln(stdout, "GitHub is played at", api)
		for name, value := range env {
			fmt.Fprintf(stdout, "%s=%s ", name, value)
		}
		fmt.Fprintln(stdout, "mitoshi serve", strings.Join(args, " "))
		<-ctx.Done()
		return nil
	}
	for name, value := range env {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	if code := server.MainServe(ctx, args, stdout, stderr); code != 0 {
		return fmt.Errorf("the server ended with %d", code)
	}
	return nil
}
