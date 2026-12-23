package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/remote"
)

const logoutTimeout = 10 * time.Second

// MainLogout asks the team server to drop the session, then deletes the saved credential.
func MainLogout(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("logout", "", "Signs you out of a team server and deletes the session saved on this machine.").
		Example("mitoshi logout --server https://mitoshi.example.com", "end the session of this machine")
	server := fs.String("server", os.Getenv("MITOSHI_SERVER"), "`URL` of the team server (default $MITOSHI_SERVER)")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	if wrong := fs.Missing("server"); wrong != "" {
		return fs.Misuse(stderr, wrong)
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
	fs := cli.New("token", "", "Prints the token that lets a sampler or a script send data to the server on this machine, or your session on a team server.").
		Example("mitoshi token", "the token of the server on this machine").
		Example(`curl -H "Authorization: Bearer $(mitoshi token)" 127.0.0.1:7788/api/config`, "read the API with it")
	server := fs.String("server", "", "`URL` of the server (default "+local.DefaultServer+")")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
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
		say(stderr, "mitoshi token: no server of yours is on "+local.DefaultServer+". Start mitoshi serve, or give the address of the one you use with --server.")
		return 1
	}
	base, err := remote.NormalizeServer(*server)
	if err != nil {
		say(stderr, "mitoshi token:", err)
		return 2
	}
	c, err := remote.Open(base, os.Getenv, os.UserHomeDir, time.Now())
	if err != nil {
		say(stderr, "mitoshi token:", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, c.Token())
	return 0
}
