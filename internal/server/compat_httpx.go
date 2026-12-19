package server

import "github.com/versatile-sh/mitoshi/internal/server/httpx"

func validRepo(repo string) bool { return httpx.ValidRepo(repo) }

type allowlist struct{ httpx.Allowlist }

func newAllowlist(patterns []string) allowlist {
	return allowlist{httpx.NewAllowlist(patterns)}
}

func (a allowlist) allows(repo string) bool { return a.Allowlist.Allows(repo) }

func hostAllowed(host, port string) bool { return httpx.HostAllowed(host, port) }
