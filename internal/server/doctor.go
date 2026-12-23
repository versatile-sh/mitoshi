package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/runref"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
)

const doctorWaits = 15 * time.Second

// MainDoctor returns the command mitoshi doctor, which tries on this machine what serve and analyze need and says how to repair what does not work.
func MainDoctor(getenv config.Env) func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return doctorCommand(ctx, args, stdout, stderr, getenv)
	}
}

func doctorCommand(ctx context.Context, args []string, stdout, stderr io.Writer, getenv config.Env) int {
	c := cli.New("doctor", "[<owner/name>]", "Says why something does not work. It tries the configuration, the token, GitHub, a repository, the store and the address of the dashboard, and changes nothing.").
		Example("mitoshi doctor", "inside a clone it also reads the runs of that repository").
		Example("mitoshi doctor owner/name", "can your token read the runs of this one?")
	d := doctor{out: stdout, getenv: getenv, state: local.StateDir(getenv, os.UserHomeDir)}
	c.StringVar(&d.file, "config", "", "configuration `file` (default: mitoshi.yaml or .json here, if there is one)")
	c.StringVar(&d.addr, "addr", strings.TrimPrefix(local.DefaultServer, "http://"), "the `address`, or the port, that mitoshi serve listens on")
	c.StringVar(&d.apiURL, "api-url", "", "GitHub API `URL`, for GitHub Enterprise Server (default $GITHUB_API_URL, else the one of github.com)")
	words, code, ok := c.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	addr, err := listenAddress(d.addr)
	if err != nil {
		return c.Misuse(stderr, cli.Sentence(err))
	}
	d.addr = addr
	d.apiURL = github.APIURL(d.apiURL, getenv)
	repo := ""
	if len(words) > 0 {
		t, err := runref.Parse(words[0])
		if err != nil || t.Repo == "" || len(words) > 1 {
			return c.Misuse(stderr, "it takes one repository, as owner/name.")
		}
		repo = t.Repo
	}
	return d.run(ctx, repo)
}

type doctor struct {
	out           io.Writer
	getenv        config.Env
	file, apiURL  string
	addr, state   string
	tried, broken int
}

func (d *doctor) run(ctx context.Context, repo string) int {
	say(d.out, "Mitoshi", governance.Version(), "on", runtime.GOOS+"/"+runtime.GOARCH+"\n")
	d.configuration()
	d.repository(ctx, d.github(ctx), repo)
	d.store()
	d.address(ctx)
	if d.broken > 0 {
		say(d.out, fmt.Sprintf("\n%d of %d to repair.", d.broken, d.tried))
		return 1
	}
	say(d.out, "\nNothing is wrong.")
	return 0
}

func (d *doctor) found(status, name, text, help string) {
	d.tried++
	if status == auth.CheckFail {
		d.broken++
	}
	cli.Entry(d.out, fmt.Sprintf("%-8s %s", status, name), text)
	if help != "" {
		cli.Entry(d.out, "", help)
	}
}

func (d *doctor) configuration() {
	const name = "configuration"
	k := checkConfig(d.file, d.getenv)
	more := strings.TrimSpace("mitoshi config check " + d.file)
	switch {
	case k.team:
		d.found(auth.CheckFail, name, k.file+" is the file of a team server, and mitoshi serve cannot read it.", "Start it in another folder, or name a file with --config.")
	case len(k.mistakes) > 0:
		d.found(auth.CheckFail, name, k.mistakes[0], more+" names every mistake.")
	case k.refused != "":
		d.found(auth.CheckFail, name, k.refused, "mitoshi serve --config "+k.file+" takes it.")
	case len(k.missing) > 0:
		d.found(auth.CheckFail, name, k.missing[0], "Set it up on this machine, or take the entry out of the file. "+more+" names all that is missing.")
	case k.file == "":
		d.found(auth.CheckOK, name, "none, and none is needed", "")
	default:
		d.found(auth.CheckOK, name, k.file+" has no mistakes", "")
	}
}

func (d *doctor) github(ctx context.Context) *github.Client {
	token, source, err := github.TokenSource(ctx, d.apiURL)
	if err != nil {
		d.found(auth.CheckFail, "token", "there is none, so only the runs of this machine can be read.", "gh auth login signs you in, and so does a token in MITOSHI_TOKEN.")
		d.found(auth.CheckSkipped, "GitHub", "needs a token", "")
		return nil
	}
	place := "the one in " + source
	if source == github.SourceGH {
		place = "the one of the gh CLI"
	}
	d.found(auth.CheckOK, "token", place, "")
	ctx, stop := context.WithTimeout(ctx, doctorWaits)
	defer stop()
	client := github.NewClient(token, d.apiURL)
	st := client.Status(ctx, source)
	if !st.Connected {
		d.unreached(st.Err)
		return nil
	}
	status, help := auth.CheckOK, ""
	who, _ := client.Login(ctx)
	text := strings.TrimSpace("answers " + who)
	if st.NoLimit {
		text += "; it sets no limit of requests"
	}
	if r := st.Rate; r != nil {
		text += fmt.Sprintf("; %d of %d requests are left until %s", r.Remaining, r.Limit, r.Reset.Local().Format("15:04"))
		if r.Remaining == 0 {
			status, help = auth.CheckFail, "Until then you see what was read before. mitoshi serve --repo owner/name follows fewer repositories and needs fewer requests."
		}
	}
	if status == auth.CheckOK && len(st.Scopes) > 0 && !slices.Contains(st.Scopes, "repo") {
		status, help = auth.CheckWarn, "The token has no scope repo, so private repositories stay hidden. "+grant(source)
	}
	d.found(status, "GitHub", text, help)
	return client
}

func grant(source string) string {
	if source == github.SourceGH {
		return "gh auth refresh --scopes repo adds it."
	}
	return "Set " + source + " to a token that has it."
}

func (d *doctor) unreached(err error) {
	text, help := github.Explain(err).Error(), "mitoshi serve shows what was read before until then."
	refused, answered := errors.AsType[*github.APIError](err)
	switch {
	case !answered:
		help = "For GitHub Enterprise Server give the address of its API with --api-url."
	case refused.Status == http.StatusUnauthorized:
		help = ""
	case refused.Status == http.StatusNotFound:
		text, help = "there is no API of GitHub at "+cmp.Or(d.apiURL, "https://api.github.com"), "The one of a GitHub Enterprise Server is at https://<its name>/api/v3. Give it with --api-url."
	}
	d.found(auth.CheckFail, "GitHub", text, help)
}

func (d *doctor) repository(ctx context.Context, client *github.Client, repo string) {
	const name = "repository"
	if repo == "" {
		here, err := runref.Folder(ctx, ".")
		if err != nil {
			d.found(auth.CheckSkipped, name, err.Error(), "mitoshi doctor owner/name tries one.")
			return
		}
		repo = here.Repo
	}
	if client == nil {
		d.found(auth.CheckSkipped, name, repo+" needs GitHub", "")
		return
	}
	ctx, stop := context.WithTimeout(ctx, doctorWaits)
	defer stop()
	runs, err := github.NewSource(client).ListRuns(ctx, repo, model.ListOptions{Limit: 1})
	switch {
	case err != nil:
		d.found(auth.CheckFail, name, repo+": "+github.Explain(err).Error(), "")
	case len(runs) == 0:
		d.found(auth.CheckWarn, name, repo+" has no run of GitHub Actions yet", "It gets one from a workflow in .github/workflows. mitoshi run -- <command> records one here.")
	default:
		d.found(auth.CheckOK, name, fmt.Sprintf("%s, its newest run is %s on %s", repo, shown(runs[0].Workflow), shown(runs[0].Branch)), "")
	}
}

func (d *doctor) store() {
	const name = "store"
	dir, isFile := strings.CutPrefix(resolveStoreDSN("", d.getenv, d.state), "file:")
	if !isFile {
		d.found(auth.CheckSkipped, name, "the database of MITOSHI_DATABASE_URL; mitoshi serve says what is wrong with it", "")
		return
	}
	if err := tryToWrite(dir); err != nil {
		d.found(auth.CheckFail, name, err.Error(), "mitoshi serve --store file:<folder> keeps it in another place.")
		return
	}
	d.found(auth.CheckOK, name, dir, "")
}

func tryToWrite(dir string) error {
	at := dir
	for {
		if _, err := os.Stat(at); !errors.Is(err, fs.ErrNotExist) || filepath.Dir(at) == at {
			break
		}
		at = filepath.Dir(at)
	}
	f, err := os.CreateTemp(at, ".mitoshi-doctor-*")
	if err != nil {
		var where *fs.PathError
		if errors.As(err, &where) {
			err = where.Err
		}
		return fmt.Errorf("%s cannot be written: %w", at, err)
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

func (d *doctor) address(ctx context.Context) {
	const name = "address"
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", d.addr)
	if err == nil {
		_ = ln.Close()
		d.found(auth.CheckOK, name, d.addr+" is free for mitoshi serve", "")
		return
	}
	base, other := "http://"+localHost(d.addr), "mitoshi serve --addr 127.0.0.1:0 takes a free one."
	switch {
	case !errors.Is(err, syscall.EADDRINUSE):
		d.found(auth.CheckFail, name, err.Error(), other)
	case isMitoshi(ctx, base):
		d.found(auth.CheckOK, name, "Mitoshi runs on "+base, "")
	default:
		d.found(auth.CheckWarn, name, "another program uses "+d.addr, other)
	}
}
