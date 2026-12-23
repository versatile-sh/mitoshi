package server

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/server/tokens"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	accessAsk      = "say what to do: explain or release."
	releaseTimeout = 10 * time.Minute
	commandActor   = "operator"
)

var accessFlags = map[string][]string{"explain": {"config", "user", "repo"}, "release": {"config", "user", "provider", "apply"}}

// MainAccess runs mitoshi access: explain prints allow or deny and the rule that decided, release frees GitHub accounts from the company sign-in they are linked to.
func MainAccess(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	c := cli.New("access", "explain | release",
		"Says if a person can read a repository on a team server and which rule decides it, or frees GitHub accounts from the company sign-in that they are linked to.").
		Example("mitoshi access explain --config mitoshi.yaml --user octocat --repo owner/name", "may this person read the repository, and why").
		Example("mitoshi access release --config mitoshi.yaml --user octocat", "list the sign-in that this account is linked to").First("config", "user")
	path := c.String("config", "", "configuration `file` of the team server")
	user := c.String("user", "", "GitHub `login` of the person")
	repo := c.String("repo", "", "explain: the repository, as `owner/name`")
	provider := c.String("provider", "", "release: every link of a sign-in provider, by its `id` in the configuration or by the address of its issuer")
	apply := c.Bool("apply", false, "release: do it; without this flag the links are only listed")
	words, code, ok := c.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	if len(words) != 1 || accessFlags[words[0]] == nil {
		return c.Misuse(stderr, accessAsk)
	}
	verb, wrong := words[0], ""
	c.Visit(func(f *flag.Flag) {
		if !slices.Contains(accessFlags[verb], f.Name) {
			wrong = f.Name
		}
	})
	switch {
	case wrong != "":
		return c.Misuse(stderr, fmt.Sprintf("mitoshi access %s has no flag --%s.", verb, wrong))
	case verb == "explain" && (*path == "" || *user == "" || *repo == ""):
		return c.Misuse(stderr, "it needs --config, --user and --repo.")
	case verb == "release" && (*path == "" || *user == "" && *provider == ""):
		return c.Misuse(stderr, "it needs --config, and --user or --provider.")
	}
	cfg, err := srvconfig.LoadConfig(*path)
	if err != nil {
		say(stderr, "mitoshi:", err)
		if firstRun(*path) {
			say(stderr, "mitoshi: this config has no GitHub App or OAuth client yet; run `mitoshi server --config "+*path+" --setup` first")
		}
		return 2
	}
	if verb == "explain" {
		return explain(ctx, cfg, *user, *repo, stdout, stderr)
	}
	if err := releaseLinks(ctx, cfg, state.LinkQuery{Login: *user, Issuer: issuerOf(cfg, *provider)}, *apply, stdout); err != nil {
		say(stderr, "mitoshi: access:", err)
		return 1
	}
	return 0
}

func issuerOf(cfg srvconfig.Config, provider string) string {
	for _, p := range append(slices.Clone(cfg.Auth.Providers), cfg.IdentityProvider()) {
		if p.ID == provider && p.Issuer != "" {
			return p.Issuer
		}
	}
	return provider
}

func releaseLinks(ctx context.Context, cfg srvconfig.Config, q state.LinkQuery, apply bool, stdout io.Writer) error {
	if !cfg.Platform.SharedState() {
		return errors.New("this server keeps the links in its memory; release them in the page Access, or start it again to release all")
	}
	ctx, cancel := context.WithTimeout(ctx, releaseTimeout)
	defer cancel()
	opts := cfg.Platform.Postgres.StoreOptions()
	opts.Migrate = pg.Verify
	st, err := store.OpenWith(cfg.Store, opts)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	pool, ok := store.PostgresPool(st)
	if !ok {
		return errors.New("platform.mode ha needs a postgres:// store")
	}
	out := releaser{state: state.NewPostgres(pool, nil, state.NewLocalNotifier()), log: st}
	if kept, ok := st.(model.TokenStore); ok {
		out.tokens = tokens.New(tokens.Config{Store: kept})
	}
	links, err := out.state.Links.Find(ctx, q)
	if err != nil {
		return fmt.Errorf("read the links: %w", err)
	}
	if len(links) == 0 {
		return errors.New("there is no such link")
	}
	if !apply {
		for _, l := range links[:min(len(links), maxShown)] {
			say(stdout, " ", l.Login, "is linked to", l.Subject, "of", l.Issuer, "since", l.Since.UTC().Format(time.DateOnly))
		}
		if more := len(links) - maxShown; more > 0 {
			say(stdout, "  and", more, "more")
		}
		say(stdout, "nothing was changed; with --apply their sessions and API tokens end, and each person links a GitHub account at the next sign-in")
		return nil
	}
	for _, l := range links {
		if err := out.release(ctx, l); err != nil {
			return fmt.Errorf("%d released, then %s: %w", out.released, l.Login, err)
		}
	}
	say(stdout, fmt.Sprintf("released: %d, sessions ended: %d, API tokens revoked: %d", out.released, out.sessions, out.revoked))
	return nil
}

type releaser struct {
	state  *state.Stores
	log    model.Store
	tokens *tokens.Service

	released, sessions, revoked int
}

func (r *releaser) say(ctx context.Context, action, target, detail string) error {
	err := r.log.Audit(ctx, model.AuditEntry{T: time.Now(), Actor: commandActor, Action: action, Target: target, Detail: detail + " via=command"})
	if err != nil {
		return fmt.Errorf("the audit log could not be written: %w", err)
	}
	return nil
}

func (r *releaser) release(ctx context.Context, l state.Link) error {
	if err := r.say(ctx, auth.ActionRelease, l.Login, auth.ReleaseDetail(l)); err != nil {
		return err
	}
	ended, ok, err := auth.ReleaseLink(ctx, r.state, l)
	r.sessions += ended
	if err != nil || !ok {
		return err
	}
	r.released++
	if r.tokens == nil {
		return nil
	}
	gone, err := r.tokens.RevokeOwnerTokens(ctx, l.Login)
	if err != nil {
		return fmt.Errorf("its API tokens: %w", err)
	}
	for _, t := range gone {
		r.revoked++
		if err := r.say(ctx, tokens.ActionRevoke, t.ID, tokens.EndedDetail(t)); err != nil {
			return err
		}
	}
	return nil
}
