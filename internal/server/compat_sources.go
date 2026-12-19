package server

import (
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

type sourceMux = sources.Mux

type sampleMux = sources.SampleMux

type disabledSource = sources.DisabledSource

type diagSource = sources.DiagSource

type testReportSource = sources.TestReportSource

func isLocalRepo(repo string) bool { return sources.IsLocalRepo(repo) }

func tokenSourceOf(getenv func(string) string, hasToken bool) string {
	return sources.TokenSourceOf(getenv, hasToken)
}

func (s *Server) diagSource(repo string) (diagSource, bool) {
	return sources.DiagFor(s.deps.Source, repo)
}
