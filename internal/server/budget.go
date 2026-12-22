package server

import (
	"context"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// RequestShare is the part of the hourly limit Mitoshi may spend on its own reads, and what this process spent of it.
type RequestShare struct {
	Percent int `json:"percent"`
	Limit   int `json:"limit"`
	Spent   int `json:"spent"`
}

// RequestBudget is what GitHub still accepts this hour from the credential in use; both parts are null without a credential or when GitHub sets no limit.
type RequestBudget struct {
	Rate  *github.RateStatus `json:"rate"`
	Share *RequestShare      `json:"share"`
}

func requestBudget(status func(context.Context) github.Status, gov *github.Governor) func(context.Context) RequestBudget {
	if status == nil || gov == nil {
		return nil
	}
	return func(ctx context.Context) RequestBudget {
		rate := status(ctx).Rate
		if rate == nil {
			return RequestBudget{}
		}
		spent := gov.Snapshot()
		return RequestBudget{Rate: rate, Share: &RequestShare{Percent: spent.Percent, Limit: rate.Limit * spent.Percent / 100, Spent: spent.Spent}}
	}
}

func (s *Server) handleBudget(w http.ResponseWriter, r *http.Request) {
	var out RequestBudget
	if s.opt.Budget != nil {
		out = s.opt.Budget(r.Context())
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
