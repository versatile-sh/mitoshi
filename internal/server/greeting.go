package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/outbound"
)

const (
	probeTimeout = time.Second
	namedRepos   = 3
)

type greeting struct {
	base, page, access   string
	repos, owners        []string
	most                 int
	account, source, app string
	ingest               string
	bare, boxed          bool
}

func (g greeting) signedOut() bool { return g.source == "" && g.app == "" }

func (g greeting) write(w io.Writer) {
	say(w, "mitoshi listening on", g.base)
	line := func(name, text string) { _, _ = fmt.Fprintf(w, "  %-13s %s\n", name, text) }
	if g.page != "" {
		line("run", g.base+"/"+g.page)
	}
	if g.access != "" {
		line("sign in", g.base+"/?access="+g.access+" for one new browser; those already signed in stay in")
	}
	line("repositories", g.followed())
	line("github", g.identity())
	if g.ingest != "" {
		line("ingest token", g.ingest+" as MITOSHI_INGEST_TOKEN on a runner; its file could not be written")
	}
	if g.bare {
		line("dashboard", "none in this build; the page says how to get it")
	}
	if g.boxed {
		line("container", "only this container can open that address; --addr 0.0.0.0:7788 --allow-remote lets your browser in")
	}
	line("to stop", "Ctrl+C")
}

func (g greeting) followed() string {
	var all []string
	if n := len(g.repos); n > namedRepos {
		all = append(all, strings.Join(g.repos[:namedRepos], ", ")+" and "+strconv.Itoa(n-namedRepos)+" more")
	} else if n > 0 {
		all = append(all, strings.Join(g.repos, ", "))
	}
	if g.most > 0 {
		who, whose := g.account, "all"
		switch {
		case g.signedOut():
			who = "you"
		case who == "":
			who = "your token"
		}
		if len(g.owners) > 0 {
			whose = "those of " + strings.Join(g.owners, ", ")
		}
		all = append(all, fmt.Sprintf("%s that %s can see, at most %d", whose, who, g.most))
	}
	if len(all) == 0 {
		return "only the runs of this machine, from mitoshi run"
	}
	if g.signedOut() {
		return strings.Join(all, ", and ") + ", as soon as you are signed in"
	}
	return strings.Join(all, ", and ")
}

func (g greeting) identity() string {
	name := "the token in " + g.source
	if g.source == "gh" {
		name = "the token of the gh CLI"
	}
	switch {
	case g.signedOut():
		return "not signed in"
	case g.source == "":
		return "the app " + g.app
	case g.app != "":
		return "the app " + g.app + " in its organizations, else " + name
	case g.account != "":
		return g.account + ", with " + name
	}
	return name
}

func inContainer() bool {
	return slices.ContainsFunc([]string{"/.dockerenv", "/run/.containerenv"}, func(mark string) bool {
		_, err := os.Stat(mark)
		return err == nil
	})
}

func whyNotListening(ctx context.Context, addr string, err error) string {
	if !errors.Is(err, syscall.EADDRINUSE) {
		return err.Error()
	}
	const another = "--addr 127.0.0.1:0 takes a free port."
	if base := "http://" + localHost(addr); isMitoshi(ctx, base) {
		return "it is already running on " + base + ". Open that, or start a second one: " + another
	}
	return "another program uses " + addr + ". " + another
}

func isMitoshi(ctx context.Context, base string) bool {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/healthz", nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{CheckRedirect: outbound.NoRedirect}).Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	var health struct {
		Name string `json:"name"`
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<10)).Decode(&health) == nil && health.Name == healthName
}

func localLogger(w io.Writer, verbose bool) *slog.Logger {
	level := slog.LevelWarn
	if verbose {
		level = slog.LevelInfo
	}
	return slog.New(ahead.Quiet(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) == 0 && a.Key == slog.TimeKey {
			return slog.String(slog.TimeKey, a.Value.Time().Format(time.TimeOnly))
		}
		return a
	}})))
}
