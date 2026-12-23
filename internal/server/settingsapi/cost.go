package settingsapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

const maxCostBody = 32 << 10

const costHistory = 20

type costVersion struct {
	Version   int       `json:"version"`
	Digest    string    `json:"digest"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
}

type costView struct {
	Version       int           `json:"version"`
	Digest        string        `json:"digest"`
	Persisted     bool          `json:"persisted"`
	MicrosPerUnit int           `json:"micros_per_unit"`
	Prices        cost.Prices   `json:"prices"`
	Defaults      cost.Prices   `json:"defaults"`
	DefaultsAsOf  string        `json:"defaults_as_of"`
	DefaultsFrom  string        `json:"defaults_source"`
	Versions      []costVersion `json:"versions"`
}

type costPut struct {
	Version int         `json:"version"`
	Prices  cost.Prices `json:"prices"`
}

// CostPrices returns the stored price table and its version, or the list prices at version 0 while none was saved.
func (s *Handlers) CostPrices(ctx context.Context) (cost.Prices, int, error) {
	rec, ok, err := s.costs.Get(ctx, settings.GlobalScope, settings.KeyCost)
	if err != nil {
		return cost.Prices{}, 0, err
	}
	if !ok {
		return cost.DefaultPrices(), 0, nil
	}
	p, err := cost.Decode(rec.Body)
	return p, rec.Version, err
}

func (s *Handlers) costViewOf(ctx context.Context) (costView, error) {
	prices, _, err := s.CostPrices(ctx)
	if err != nil {
		return costView{}, err
	}
	rec, _, err := s.costs.Get(ctx, settings.GlobalScope, settings.KeyCost)
	if err != nil {
		return costView{}, err
	}
	v := costView{
		Version: rec.Version, Digest: rec.Digest, Persisted: s.costsKept, MicrosPerUnit: cost.MicrosPerUnit,
		Prices: prices, Defaults: cost.DefaultPrices(), DefaultsAsOf: cost.DefaultsAsOf, DefaultsFrom: cost.DefaultsSource,
		Versions: []costVersion{},
	}
	hist, err := s.costs.History(ctx, settings.GlobalScope, settings.KeyCost, costHistory)
	if err != nil && !errors.Is(err, settings.ErrUnsupported) {
		return costView{}, err
	}
	for _, h := range hist {
		v.Versions = append(v.Versions, costVersion{Version: h.Version, Digest: h.Digest, Actor: h.Actor, CreatedAt: h.CreatedAt})
	}
	return v, nil
}

// MountCost registers the price table endpoints; both need the settings administrator action.
func (s *Handlers) MountCost(mux httpx.Router) {
	mux.HandleFunc("GET /api/settings/cost", s.handleCostGet)
	mux.HandleFunc("PUT /api/settings/cost", s.handleCostPut)
}

func (s *Handlers) handleCostGet(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.G.SettingsActor(w, r); !ok {
		return
	}
	v, err := s.costViewOf(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the price table could not be read")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (s *Handlers) handleCostPut(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.G.SettingsActor(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	var body costPut
	if !httpx.DecodeJSON(w, r, maxCostBody, true, &body, "the body is not a valid price table update") {
		return
	}
	if body.Prices.Budget == nil {
		stored, _, err := s.CostPrices(r.Context())
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "the price table could not be read")
			return
		}
		body.Prices.Budget = stored.Budget
	}
	if err := body.Prices.Validate(); err != nil {
		httpx.WriteValidation(w, r, "the price table is not valid", []httpx.FieldError{{Field: "prices", Message: err.Error()}})
		return
	}
	doc, err := json.Marshal(body.Prices)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the price table could not be encoded")
		return
	}
	ctx, done := httpx.Finish(guard.WithActor(r.Context(), actor))
	defer done()
	var auditFailed bool
	_, err = s.costs.Put(ctx, settings.Write{
		Scope: settings.GlobalScope, Key: settings.KeyCost, Expected: body.Version, Body: doc, Actor: actor,
		Record: func(before, after settings.Record) error {
			detail := "cost version=" + strconv.Itoa(after.Version) + " before_digest=" + before.Digest + " after_digest=" + after.Digest
			if err := s.G.Err(ctx, actor, "settings.update", "settings", detail); err != nil {
				auditFailed = true
				return err
			}
			return nil
		},
	})
	switch {
	case errors.Is(err, settings.ErrConflict):
		httpx.WriteProblem(w, r, http.StatusConflict, "the price table changed since you loaded it; reload and retry")
	case auditFailed:
		s.metrics.AuditFailed.Add(1)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the change could not be recorded in the audit log")
	case err != nil:
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the price table could not be saved")
	default:
		v, verr := s.costViewOf(r.Context())
		if verr != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "the price table was saved but could not be read back")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, v)
	}
}
