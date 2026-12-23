package server

import (
	"context"
	"net/http"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// RequestShare is the part of the hourly limit Mitoshi may spend on its own reads, and what this process spent of it.
type RequestShare struct {
	Percent int `json:"percent"`
	Limit   int `json:"limit"`
	Spent   int `json:"spent"`
}

// RequestBudget is what GitHub still accepts this hour from the credential in use. Both parts are null without a credential, and with NoLimit where GitHub counts no requests.
type RequestBudget struct {
	Rate    *github.RateStatus `json:"rate"`
	Share   *RequestShare      `json:"share"`
	NoLimit bool               `json:"no_limit,omitempty"`
}

func requestBudget(status func(context.Context) github.Status, gov *github.Governor) func(context.Context) RequestBudget {
	if status == nil || gov == nil {
		return nil
	}
	return func(ctx context.Context) RequestBudget {
		st := status(ctx)
		if st.Rate == nil {
			return RequestBudget{NoLimit: st.NoLimit}
		}
		spent := gov.Snapshot()
		now := newestRate(*st.Rate, spent)
		return RequestBudget{Rate: &now, Share: &RequestShare{Percent: spent.Percent, Limit: now.Limit * spent.Percent / 100, Spent: spent.Spent}}
	}
}

const sameHour = 30 * time.Second

func newestRate(probed github.RateStatus, seen github.BudgetStatus) github.RateStatus {
	switch {
	case seen.Limit <= 0 || seen.Remaining < 0 || probed.Reset.After(seen.Reset.Add(sameHour)):
		return probed
	case seen.Reset.After(probed.Reset.Add(sameHour)):
		return github.RateStatus{Limit: seen.Limit, Remaining: seen.Remaining, Reset: seen.Reset.UTC()}
	}
	probed.Remaining = min(probed.Remaining, seen.Remaining)
	return probed
}

func (s *Server) handleBudget(w http.ResponseWriter, r *http.Request) {
	var out RequestBudget
	if s.opt.Budget != nil {
		out = s.opt.Budget(r.Context())
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
