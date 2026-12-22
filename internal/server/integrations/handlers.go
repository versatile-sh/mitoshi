package integrations

import (
	"context"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/dto"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

type integrationSink struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Target        string   `json:"target"`
	On            []string `json:"on"`
	Repos         []string `json:"repos"`
	URLConfigured bool     `json:"url_configured"`
	Signed        bool     `json:"signed"`
}

type webhookView struct {
	Configured bool              `json:"configured"`
	Deliveries map[string]uint64 `json:"deliveries"`
}

type appView struct {
	Configured     bool        `json:"configured"`
	AppID          int64       `json:"app_id"`
	InstallationID int64       `json:"installation_id"`
	OAuth          bool        `json:"oauth"`
	Webhook        webhookView `json:"webhook"`
}

type mcpStatusView struct {
	Stdio   mcpStdioView        `json:"stdio"`
	HTTP    *mcpapi.HTTPView    `json:"http"`
	Tools   []mcp.ToolInfo      `json:"tools"`
	Clients []mcpapi.ClientView `json:"clients"`
}

type mcpStdioView struct {
	Command   string `json:"command"`
	Reporting bool   `json:"reporting"`
}

type sourceView struct {
	Repo          string        `json:"repo"`
	Source        string        `json:"source"`
	LastDelivery  *time.Time    `json:"last_delivery"`
	PollIntervalS *float64      `json:"poll_interval_s"`
	State         string        `json:"state"`
	CallsPerHour  int           `json:"api_calls_per_hour"`
	BilledPerHour int           `json:"billed_calls_per_hour"`
	CondPerHour   int           `json:"conditional_hits_per_hour"`
	CacheHits     int           `json:"cache_hits_per_hour"`
	RateLimitLow  bool          `json:"rate_limit_low"`
	Identity      *IdentityView `json:"identity"`
}

type integrationsView struct {
	Mode     string               `json:"mode"`
	Sources  []sourceView         `json:"sources"`
	MCP      mcpStatusView        `json:"mcp"`
	Snippets []mcpapi.SnippetView `json:"snippets"`
	GitHub   appView              `json:"github"`
	Sinks    []integrationSink    `json:"sinks"`
}

func (s *Handlers) sinksView() []integrationSink {
	out := []integrationSink{}
	if s.opt.Actions == nil {
		return out
	}
	ac := s.opt.Actions()
	if ac == nil {
		return out
	}
	for _, view := range dto.MaskSinks(ac.SinkSpecs(), dto.AllSinks) {
		sp := view.Spec
		out = append(out, integrationSink{
			ID: view.ID, Kind: view.Kind, Target: view.Target, On: view.On, Repos: view.Repos,
			URLConfigured: sp.URLEnv == "" || os.Getenv(sp.URLEnv) != "", Signed: sp.Type == notify.TypeWebhook && sp.SecretEnv != "" && os.Getenv(sp.SecretEnv) != "",
		})
	}
	return out
}

func (s *Handlers) sourcesView(ctx context.Context) []sourceView {
	out := []sourceView{}
	sp, ok := s.deps.Hub.(sourcer)
	if !ok {
		return out
	}
	for _, in := range sp.Sources() {
		if sources.IsLocalRepo(in.Repo) {
			continue
		}
		v := sourceView{Repo: in.Repo, Source: in.Source, State: in.State, CallsPerHour: in.CallsPerHour, BilledPerHour: in.BilledPerHour, CondPerHour: in.ConditionalPerHour, CacheHits: in.CacheHitsPerHour, RateLimitLow: in.RateLimitLow}
		if in.PollInterval > 0 {
			sec := in.PollInterval.Seconds()
			v.PollIntervalS = &sec
		}
		if !in.LastDelivery.IsZero() {
			t := in.LastDelivery
			v.LastDelivery = &t
		}
		if s.deps.Identity != nil {
			id := s.deps.Identity(ctx, in.Repo)
			v.Identity = &id
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return stateRank(out[i].State) < stateRank(out[j].State) })
	return out
}

func stateRank(state string) int {
	switch state {
	case live.StateActive:
		return 0
	case live.StateWebhook:
		return 1
	case live.StateIdle:
		return 2
	}
	return 3
}

// Handle writes the integrations view for a settings administrator.
func (s *Handlers) Handle(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.G.SettingsActor(w, r); !ok {
		return
	}
	app := appView{OAuth: s.opt.Auth != nil, Webhook: webhookView{Configured: len(s.opt.WebhookSecret) > 0, Deliveries: s.metrics.WebhookCounts()}}
	if a := s.opt.App(); a != nil {
		app.Configured, app.AppID, app.InstallationID = true, a.AppID, a.InstallationID
	}
	httpView := s.mcp.HTTPView(r)
	httpx.WriteJSON(w, http.StatusOK, integrationsView{
		Mode:    s.opt.Mode,
		Sources: s.sourcesView(r.Context()),
		MCP: mcpStatusView{
			Stdio:   mcpStdioView{Command: "mitoshi mcp", Reporting: s.G.IngestToken() != ""},
			HTTP:    httpView,
			Tools:   mcp.Tools(),
			Clients: s.mcp.Clients(),
		},
		Snippets: append(mcpapi.Snippets(), mcpapi.HTTPSnippets(httpView)...),
		GitHub:   app,
		Sinks:    s.sinksView(),
	})
}
