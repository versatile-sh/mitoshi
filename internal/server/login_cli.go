package server

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/remote"
)

const logoutTimeout = 10 * time.Second

// MainLogout asks the team server to drop the session, then deletes the saved credential.
func MainLogout(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("logout", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", os.Getenv("MITOSHI_SERVER"), "base URL of the team server")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	base, err := remote.NormalizeServer(*server)
	if err != nil {
		say(stderr, "mitoshi logout:", err)
		return 2
	}
	dir, err := remote.CredentialDir(os.Getenv, os.UserHomeDir)
	if err != nil {
		say(stderr, "mitoshi logout:", err)
		return 1
	}
	cred, err := remote.LoadCredential(dir, base)
	if errors.Is(err, os.ErrNotExist) {
		say(stdout, "not signed in to", base)
		return 0
	}
	if err == nil && !cred.Expired(time.Now()) {
		lctx, cancel := context.WithTimeout(ctx, logoutTimeout)
		if lerr := remote.New(base, cred).Logout(lctx); lerr != nil {
			say(stderr, "mitoshi logout: the server could not drop the session:", lerr)
		}
		cancel()
	}
	if err := remote.DeleteCredential(dir, base); err != nil {
		say(stderr, "mitoshi logout: could not delete the saved session:", err)
		return 1
	}
	say(stdout, "signed out of", base)
	return 0
}

// MainToken prints the token of the local server on the port of --server, or the session of a team server.
func MainToken(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("token", flag.ContinueOnError)
	fset.SetOutput(stderr)
	server := fset.String("server", "", "URL of the server (default "+local.DefaultServer+")")
	if err := fset.Parse(args); err != nil {
		return 2
	}
	tok := ""
	if *server == "" {
		tok = local.ResolveToken("", local.DefaultServer, os.Getenv, os.ReadFile)
	} else if at, err := local.ValidateServer(*server); err == nil {
		tok = local.FileToken(at, os.Getenv, os.ReadFile)
	}
	if tok != "" {
		_, _ = fmt.Fprintln(stdout, tok)
		return 0
	}
	if *server == "" {
		say(stderr, "mitoshi token: no local token found; start mitoshi serve first")
		return 1
	}
	c, err := remote.Open(*server, os.Getenv, os.UserHomeDir, time.Now())
	if err != nil {
		say(stderr, "mitoshi token:", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, c.Token())
	return 0
}
