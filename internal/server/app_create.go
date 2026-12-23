package server

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	appCreateTimeout = 10 * time.Minute
	defaultWebHost   = "https://github.com"
	appHomepage      = "https://github.com/versatile-sh/mitoshi"
	appRightsGuide   = appHomepage + "/blob/main/docs/guide/06-team-server.md#the-rights-of-the-app"
)

//go:embed app_create.html
var appCreateHTML string

var appCreatePage = httpx.PlainPage(appCreateHTML)

type appRight struct {
	Name string
	For  string
	key  string
}

var localRights = []appRight{
	{key: "actions", Name: "Actions", For: "The runs with their jobs, steps and logs."},
	{key: "checks", Name: "Checks", For: "The checks of a pull request, and what GitHub notes about a failed job."},
	{key: "contents", Name: "Contents", For: "The workflow file, for the lines between jobs. GitHub gives this right for all files; Mitoshi reads no other."},
	{key: "metadata", Name: "Metadata", For: "The names of the repositories."},
	{key: "pull_requests", Name: "Pull requests", For: "Pull requests with their files and reviews."},
}

type appManifest struct {
	Name        string            `json:"name"`
	URL         string            `json:"url"`
	RedirectURL string            `json:"redirect_url"`
	Public      bool              `json:"public"`
	Permissions map[string]string `json:"default_permissions"`
}

func localManifest(name, redirect string) appManifest {
	asked := make(map[string]string, len(localRights))
	for _, r := range localRights {
		asked[r.key] = "read"
	}
	return appManifest{Name: name, URL: appHomepage, RedirectURL: redirect, Permissions: asked}
}

type manifestConversion struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	PEM  string `json:"pem"`
}

type appExchange func(ctx context.Context, code string) (manifestConversion, error)

func githubExchange(apiURL string) appExchange {
	return func(ctx context.Context, code string) (manifestConversion, error) {
		var out manifestConversion
		c := github.NewClient("", apiURL)
		path := "/app-manifests/" + url.PathEscape(code) + "/conversions"
		if err := c.Send(ctx, http.MethodPost, path, nil, &out); err != nil {
			return manifestConversion{}, err
		}
		return out, nil
	}
}

type appCreateView struct {
	Failed     bool
	InstallURL string
	Action     string
	Manifest   string
	Rights     []appRight
	Guide      string
}

type appCreateFlow struct {
	manifest appManifest
	action   string
	state    string
	exchange appExchange
	stateDir string
	webHost  string
	done     chan appResult
}

type appResult struct {
	creds github.AppCredentials
	err   error
}

func (f *appCreateFlow) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", f.serveForm)
	mux.HandleFunc("GET /callback", f.callback)
	return mux
}

func (f *appCreateFlow) serveForm(w http.ResponseWriter, _ *http.Request) {
	raw, err := json.Marshal(f.manifest)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	httpx.WritePlain(w, http.StatusOK, appCreatePage, appCreateView{
		Action: f.action + "?state=" + url.QueryEscape(f.state), Manifest: string(raw), Rights: localRights, Guide: appRightsGuide,
	})
}

func (f *appCreateFlow) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(f.state)) != 1 || q.Get("code") == "" {
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}
	conv, err := f.exchange(r.Context(), q.Get("code"))
	if err == nil && (conv.ID <= 0 || conv.PEM == "") {
		err = errors.New("GitHub reply is missing the app id or key")
	}
	var creds github.AppCredentials
	if err == nil {
		creds = github.AppCredentials{AppID: conv.ID, Slug: conv.Slug, PrivateKeyPEM: []byte(conv.PEM)}
		err = github.SaveAppCredentials(f.stateDir, creds)
	}
	if err != nil {
		httpx.WritePlain(w, http.StatusBadGateway, appCreatePage, appCreateView{Failed: true})
		f.finish(appResult{err: err})
		return
	}
	httpx.WritePlain(w, http.StatusOK, appCreatePage, appCreateView{InstallURL: installURL(f.webHost, creds.Slug)})
	f.finish(appResult{creds: github.AppCredentials{AppID: creds.AppID, Slug: creds.Slug}})
}

func (f *appCreateFlow) finish(r appResult) {
	select {
	case f.done <- r:
	default:
	}
}

func installURL(webHost, slug string) string {
	return strings.TrimRight(webHost, "/") + "/apps/" + url.PathEscape(slug) + "/installations/new"
}

func appActionURL(webHost, org string) string {
	h := strings.TrimRight(webHost, "/")
	if org != "" {
		return h + "/organizations/" + url.PathEscape(org) + "/settings/apps/new"
	}
	return h + "/settings/apps/new"
}

// MainApp runs `mitoshi app create`: the GitHub App manifest flow with a localhost callback.
func MainApp(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("app create", "", "Creates a GitHub App of your own that mitoshi serve uses instead of your gh token. You confirm it in the browser.").
		Example("mitoshi app create", "in your own account").
		Example("mitoshi app create --org acme", "in an organization that you own")
	org := fs.String("org", "", "create it in this `organization` instead of your account")
	name := fs.String("name", "", "`name` of the app, which nobody else on GitHub may have (default mitoshi-<random>)")
	noOpen := fs.Bool("no-open", false, "print the address instead of opening the browser")
	force := fs.Bool("force", false, "replace the app that is stored on this machine")
	webHost := fs.String("web-url", defaultWebHost, "web `URL` of GitHub Enterprise Server")
	apiURL := fs.String("api-url", "", "API `URL` of GitHub Enterprise Server")
	if words, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	} else if len(words) != 1 || words[0] != "create" {
		return fs.Misuse(stderr, "it is mitoshi app create.")
	}
	stateDir := local.StateDir(os.Getenv, os.UserHomeDir)
	if _, exists, err := github.LoadAppCredentials(stateDir); err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	} else if exists && !*force {
		say(stderr, "mitoshi: an app is already stored in", stateDir, "(use --force to replace it)")
		return 1
	}
	ctx, cancel := context.WithTimeout(ctx, appCreateTimeout)
	defer cancel()
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	appName := *name
	if appName == "" {
		appName = "mitoshi-" + strings.ToLower(strings.Map(alnum, httpx.RandomToken(8)))
	}
	base := "http://" + ln.Addr().String()
	flow := &appCreateFlow{
		manifest: localManifest(appName, base+"/callback"),
		action:   appActionURL(*webHost, *org),
		state:    httpx.RandomToken(24),
		exchange: githubExchange(*apiURL),
		stateDir: stateDir,
		webHost:  *webHost,
		done:     make(chan appResult, 1),
	}
	srv := &http.Server{Handler: flow.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		sctx, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		_ = srv.Shutdown(sctx)
	}()
	say(stdout, "open this URL to approve the GitHub App:", base+"/")
	if !*noOpen {
		if err := openBrowser(base + "/"); err != nil {
			say(stderr, "mitoshi: could not open the browser; open the URL above yourself")
		}
	}
	select {
	case res := <-flow.done:
		if res.err != nil {
			say(stderr, "mitoshi: app creation failed:", res.err)
			return 1
		}
		say(stdout, fmt.Sprintf("created %s; key stored in %s (0600, never printed)", res.creds, stateDir))
		say(stdout, "install it on each organization to follow:", installURL(*webHost, res.creds.Slug))
		say(stdout, "then run mitoshi serve; it prefers the app over your gh token for every owner where it is installed")
		return 0
	case <-ctx.Done():
		say(stderr, "mitoshi: timed out waiting for the approval")
		return 1
	}
}

func alnum(r rune) rune {
	if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
		return r
	}
	return -1
}
