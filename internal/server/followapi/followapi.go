// Package followapi serves the runs a person follows: how far each one is, and the wish to follow one or to stop.
package followapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/follow"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	maxBody  = 16 << 10
	rate     = 2
	burst    = 40
	patience = 25 * time.Second
)

// Rights say what the caller may read; *api.Handlers has them.
type Rights interface {
	Authorize(w http.ResponseWriter, r *http.Request, repo string, actions ...rbac.Action) bool
	CanDo(r *http.Request, repo string, actions ...rbac.Action) bool
}

// Config are the collaborators of the handlers. Without a Service nothing can be followed, and Sinks lists what a caller can choose to tell of an end.
type Config struct {
	G        *guard.Guard
	Sessions *auth.Handlers
	Rights   Rights
	Service  *follow.Service
	Sinks    func(r *http.Request) []notify.Spec
	Team     bool
	Log      *slog.Logger
	Now      func() time.Time
}

// Handlers serve /api/follows.
type Handlers struct {
	Config
	limit *httpx.Limiter
}

// New returns the handlers.
func New(c Config) *Handlers {
	return &Handlers{Config: c, limit: httpx.NewLimiter(rate, burst, c.Now)}
}

// Mount registers the routes.
func (s *Handlers) Mount(mux httpx.Router) {
	mux.HandleFunc("GET /api/follows", s.list)
	mux.HandleFunc("POST /api/follows", s.follow)
	mux.HandleFunc("DELETE /api/follows", s.unfollow)
}

type sinkView struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type followView struct {
	Repo        string           `json:"repo"`
	ID          int64            `json:"id"`
	Attempt     int              `json:"attempt"`
	Number      int              `json:"number"`
	Workflow    string           `json:"workflow"`
	Title       string           `json:"title"`
	Branch      string           `json:"branch"`
	Status      model.Status     `json:"status"`
	Conclusion  model.Conclusion `json:"conclusion"`
	StartedAt   string           `json:"started_at"`
	EndedAt     string           `json:"ended_at"`
	JobsDone    int              `json:"jobs_done"`
	JobsTotal   int              `json:"jobs_total"`
	JobsFailed  int              `json:"jobs_failed"`
	ExpectedS   int              `json:"expected_s"`
	Sinks       []string         `json:"sinks"`
	FollowedAt  string           `json:"followed_at"`
	CheckedAt   string           `json:"checked_at"`
	NextCheckAt string           `json:"next_check_at"`
	Note        string           `json:"note"`
}

type listView struct {
	Limit   int          `json:"limit"`
	Sinks   []sinkView   `json:"sinks"`
	Follows []followView `json:"follows"`
}

type request struct {
	Repo  string   `json:"repo"`
	ID    int64    `json:"id"`
	Sinks []string `json:"sinks"`
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func takes(sinks []notify.Spec, name, repo string) bool {
	return slices.ContainsFunc(sinks, func(s notify.Spec) bool { return s.Name == name && s.Takes(repo) })
}

func viewOf(f model.Follow, sinks []notify.Spec) followView {
	st := f.State
	return followView{
		Repo: f.Repo, ID: f.ID, Attempt: st.Attempt, Number: st.Number, Workflow: st.Workflow, Title: st.Title, Branch: st.Branch,
		Status: st.Status, Conclusion: st.Conclusion, StartedAt: stamp(st.StartedAt), EndedAt: stamp(st.EndedAt),
		JobsDone: st.JobsDone, JobsTotal: st.JobsTotal, JobsFailed: st.JobsFailed, ExpectedS: st.ExpectedS,
		Sinks:      slices.DeleteFunc(append([]string{}, f.Sinks...), func(name string) bool { return !takes(sinks, name, f.Repo) }),
		FollowedAt: stamp(f.FollowedAt), CheckedAt: stamp(st.CheckedAt), NextCheckAt: stamp(st.NextAt), Note: st.Note,
	}
}

func (s *Handlers) personOf(r *http.Request) (key string, code int) {
	who := settingsapi.LocalUserKey
	if s.Team {
		sess, ok := s.Sessions.LiveSession(r)
		switch {
		case !ok:
			return "", http.StatusUnauthorized
		case sess.APIToken() != nil || !sess.Admitted():
			return "", http.StatusForbidden
		}
		who = sess.Person()
	}
	key, err := store.UserKey(who)
	if err != nil {
		return "", http.StatusForbidden
	}
	return key, 0
}

func (s *Handlers) person(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.Service == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "this server follows no runs")
		return "", false
	}
	key, code := s.personOf(r)
	switch {
	case code == http.StatusUnauthorized:
		httpx.WriteProblem(w, r, code, "login required")
	case code != 0:
		if _, viaToken := auth.TokenIdentityFrom(r.Context()); viaToken {
			httpx.WriteProblem(w, r, code, "follow runs from a signed-in session, not with a token")
			break
		}
		httpx.WriteProblemCode(w, r, code, model.CodeNotLinked, guard.MsgLinkRequired)
	default:
		return key, true
	}
	return "", false
}

// Subscribe hears of every change in what the person of r follows; it is nil for a caller who is no person.
func (s *Handlers) Subscribe(r *http.Request) *follow.Sub {
	if s.Service == nil {
		return nil
	}
	key, code := s.personOf(r)
	if code != 0 {
		return nil
	}
	return s.Service.Subscribe(key)
}

func (s *Handlers) list(w http.ResponseWriter, r *http.Request) {
	person, ok := s.person(w, r)
	if !ok {
		return
	}
	rows, err := s.Service.Follows(r.Context(), person)
	if err != nil {
		s.Log.WarnContext(r.Context(), "followed runs could not be read", "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the followed runs could not be read")
		return
	}
	sinks := s.Sinks(r)
	out := listView{Limit: follow.Limit, Sinks: []sinkView{}, Follows: []followView{}}
	for _, sp := range sinks {
		out.Sinks = append(out.Sinks, sinkView{Name: sp.Name, Kind: sp.Type})
	}
	may := map[string]bool{}
	for _, row := range rows {
		ok, asked := may[row.Repo]
		if !asked {
			ok = s.Rights.CanDo(r, row.Repo, rbac.ActionReadRuns)
			may[row.Repo] = ok
		}
		if ok {
			out.Follows = append(out.Follows, viewOf(row, sinks))
		}
	}
	body, err := json.Marshal(out)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the followed runs could not be written")
		return
	}
	sum := sha256.Sum256(body)
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

func (s *Handlers) follow(w http.ResponseWriter, r *http.Request) {
	person, ok := s.person(w, r)
	if !ok || !s.G.MutationAllowed(w, r) || !s.allow(w, r, person) {
		return
	}
	var in request
	if !httpx.DecodeJSON(w, r, maxBody, true, &in, "the body does not name a run to follow") {
		return
	}
	if in.ID <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid id")
		return
	}
	if !s.Rights.Authorize(w, r, in.Repo, rbac.ActionReadRuns) {
		return
	}
	sinks, known := []string{}, s.Sinks(r)
	for i, name := range in.Sinks {
		if !takes(known, name, in.Repo) {
			httpx.WriteValidation(w, r, "a sink cannot be told about this run", []httpx.FieldError{{
				Field: "sinks." + strconv.Itoa(i), Message: "There is no sink with this name that takes messages about " + in.Repo + ".",
			}})
			return
		}
		if !slices.Contains(sinks, name) {
			sinks = append(sinks, name)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), patience)
	defer cancel()
	row, err := s.Service.Follow(ctx, person, in.Repo, in.ID, sinks)
	switch {
	case errors.Is(err, follow.ErrFull):
		httpx.WriteProblem(w, r, http.StatusConflict, "You follow "+strconv.Itoa(follow.Limit)+" runs that still go on, which is the most. Stop following one of them first.")
	case errors.Is(err, follow.ErrNotRead):
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	case err != nil:
		s.Log.WarnContext(ctx, "a run could not be followed", "repo", in.Repo, "run", in.ID, "err", err.Error())
		httpx.UpstreamProblem(s.Now, w, r, err, "GitHub did not answer, so the run cannot be followed yet")
	default:
		httpx.WriteJSON(w, http.StatusOK, viewOf(row, known))
	}
}

func (s *Handlers) allow(w http.ResponseWriter, r *http.Request, person string) bool {
	if s.limit.Allow(person) {
		return true
	}
	w.Header().Set("Retry-After", "1")
	httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
	return false
}

func (s *Handlers) unfollow(w http.ResponseWriter, r *http.Request) {
	person, ok := s.person(w, r)
	if !ok || !s.allow(w, r, person) {
		return
	}
	if s.Team && !s.Sessions.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	repo, id, _, ok := api.RunParams(w, r, httpx.PlainFail)
	if !ok {
		return
	}
	if !httpx.ValidRepo(repo) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid repo")
		return
	}
	if err := s.Service.Unfollow(r.Context(), person, repo, id); err != nil {
		s.Log.WarnContext(r.Context(), "a run could not be let go", "repo", repo, "run", id, "err", err.Error())
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the run could not be let go")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
