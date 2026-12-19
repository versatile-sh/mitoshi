package scim

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const actor = "scim"

// Handlers serves the SCIM 2.0 endpoints under /scim/v2 behind the SCIM bearer token.
type Handlers struct {
	Guard   *guard.Guard
	Auth    *auth.Auth
	Dir     state.Directory
	Grants  *Grants
	BaseURL string
	Log     *slog.Logger
	Now     func() time.Time
}

// Mount registers every SCIM route on mux.
func (h *Handlers) Mount(mux httpx.Router) {
	routes := []struct {
		pattern string
		fn      http.HandlerFunc
	}{
		{"GET /scim/v2/ServiceProviderConfig", h.serviceProviderConfig},
		{"GET /scim/v2/ResourceTypes", h.resourceTypes},
		{"GET /scim/v2/ResourceTypes/{id}", h.resourceType},
		{"GET /scim/v2/Schemas", h.schemas},
		{"GET /scim/v2/Schemas/{id}", h.schema},
		{"POST /scim/v2/Users", h.createUser},
		{"GET /scim/v2/Users", h.listUsers},
		{"GET /scim/v2/Users/{id}", h.getUser},
		{"PUT /scim/v2/Users/{id}", h.putUser},
		{"PATCH /scim/v2/Users/{id}", h.patchUser},
		{"DELETE /scim/v2/Users/{id}", h.deleteUser},
		{"POST /scim/v2/Groups", h.createGroup},
		{"GET /scim/v2/Groups", h.listGroups},
		{"GET /scim/v2/Groups/{id}", h.getGroup},
		{"PUT /scim/v2/Groups/{id}", h.putGroup},
		{"PATCH /scim/v2/Groups/{id}", h.patchGroup},
		{"DELETE /scim/v2/Groups/{id}", h.deleteGroup},
	}
	for _, rt := range routes {
		mux.HandleFunc(rt.pattern, h.authed(rt.fn))
	}
}

func (h *Handlers) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.Guard.SCIMAuthorize(w, r, func(w http.ResponseWriter, _ *http.Request, status int, detail string) {
			writeError(w, status, "", detail)
		}) {
			return
		}
		next(w, r)
	}
}

func (h *Handlers) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Handlers) location(kind, id string) string {
	return strings.TrimRight(h.BaseURL, "/") + "/scim/v2/" + kind + "/" + id
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", ContentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, typ, detail string) {
	writeJSON(w, status, errorOut{Schemas: []string{SchemaError}, Status: strconv.Itoa(status), ScimType: typ, Detail: detail})
}

func (h *Handlers) fail(w http.ResponseWriter, err error) {
	var se *scimError
	switch {
	case errors.As(err, &se):
		writeError(w, se.status, se.typ, se.detail)
	case errors.Is(err, state.ErrDirExists):
		writeError(w, http.StatusConflict, "uniqueness", "the name is already in use")
	case errors.Is(err, state.ErrDirMissing):
		writeError(w, http.StatusNotFound, "", "resource not found")
	case errors.Is(err, state.ErrDirStale):
		writeError(w, http.StatusConflict, "", "the resource changed while it was being written; retry")
	default:
		if h.Log != nil {
			h.Log.Warn("scim directory failure", "err", err.Error())
		}
		writeError(w, http.StatusInternalServerError, "", "the directory is unavailable")
	}
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "tooLarge", "request body is too large")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalidSyntax", "the body is not valid JSON for this resource")
		return false
	}
	return true
}

func (h *Handlers) audit(w http.ResponseWriter, r *http.Request, action, target, detail string) bool {
	if h.Guard.Err(r.Context(), actor, action, target, detail) == nil {
		return true
	}
	h.Guard.Metrics.AuditFailed.Add(1)
	writeError(w, http.StatusInternalServerError, "", "the change could not be recorded in the audit log")
	return false
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

func validID(id string) bool { return id != "" && len(id) <= core.MaxClaimLen }

func (h *Handlers) paging(w http.ResponseWriter, r *http.Request) (start, count int, ok bool) {
	q := r.URL.Query()
	start, count = 1, defaultCount
	for _, p := range []struct {
		name string
		dst  *int
	}{{"startIndex", &start}, {"count", &count}} {
		raw := q.Get(p.name)
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalidValue", p.name+" must be an integer")
			return 0, 0, false
		}
		*p.dst = n
	}
	return max(start, 1), min(max(count, 0), maxCount), true
}

func (h *Handlers) listQuery(w http.ResponseWriter, r *http.Request, fields map[string]string) (f []state.DirFilter, start, count int, ok bool) {
	f, err := parseFilter(r.URL.Query().Get("filter"), fields)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalidFilter", "only eq filters on userName, externalId, id, displayName and emails.value, joined by and, are supported")
		return nil, 0, 0, false
	}
	start, count, ok = h.paging(w, r)
	return f, start, count, ok
}

func (h *Handlers) identities(u state.DirUser) []string {
	out := []string{u.ID, u.ExternalID}
	return append(out, u.Keys()...)
}

func (h *Handlers) deprovision(users ...state.DirUser) (int, []string) {
	seen := map[string]bool{}
	n := 0
	var subs []string
	for _, u := range users {
		for _, id := range h.identities(u) {
			k := strings.ToLower(strings.TrimSpace(id))
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			gone, s := h.Auth.DeprovisionIdentity(k)
			n += gone
			subs = append(subs, s...)
		}
	}
	return n, subs
}

func (h *Handlers) reinstate(u state.DirUser) {
	for _, id := range append(h.identities(u), u.Blocked...) {
		h.Auth.ReinstateSubject(id)
	}
}

func (h *Handlers) changed() {
	if h.Grants != nil {
		h.Grants.Bump()
	}
}

func validUser(u state.DirUser) error {
	switch {
	case u.UserName == "" || len(u.UserName) > maxName:
		return badPatch("invalidValue", "userName is required and at most 512 bytes")
	case len(u.ExternalID) > maxName || len(u.DisplayName) > maxName || len(u.GivenName) > maxName || len(u.FamilyName) > maxName:
		return badPatch("invalidValue", "a text attribute is too long")
	case len(u.Emails) > maxEmails:
		return badPatch("invalidValue", "too many emails")
	}
	for _, e := range u.Emails {
		if len(e.Value) > maxName {
			return badPatch("invalidValue", "an email is too long")
		}
	}
	return nil
}

func validGroup(g state.DirGroup) error {
	if g.DisplayName == "" || len(g.DisplayName) > maxName || len(g.ExternalID) > maxName {
		return badPatch("invalidValue", "displayName is required and at most 512 bytes")
	}
	if len(g.Members) > maxMembers {
		return badPatch("invalidValue", "too many members")
	}
	return nil
}

func (h *Handlers) mutateUser(ctx context.Context, id string, fn func(*state.DirUser) error) (before, after state.DirUser, err error) {
	for range mutationTries {
		cur, ok, gerr := h.Dir.GetUser(ctx, id)
		if gerr != nil {
			return before, after, gerr
		}
		if !ok {
			return before, after, state.ErrDirMissing
		}
		next := cur
		next.Emails = slices.Clone(cur.Emails)
		if err = fn(&next); err != nil {
			return cur, cur, err
		}
		if err = validUser(next); err != nil {
			return cur, cur, err
		}
		next.Modified = h.now()
		saved, uerr := h.Dir.UpdateUser(ctx, next)
		if errors.Is(uerr, state.ErrDirStale) {
			err = uerr
			continue
		}
		return cur, saved, uerr
	}
	return before, after, err
}

func (h *Handlers) mutateGroup(ctx context.Context, id string, fn func(*state.DirGroup) error) (before, after state.DirGroup, err error) {
	for range mutationTries {
		cur, ok, gerr := h.Dir.GetGroup(ctx, id)
		if gerr != nil {
			return before, after, gerr
		}
		if !ok {
			return before, after, state.ErrDirMissing
		}
		next := cur
		next.Members = slices.Clone(cur.Members)
		if err = fn(&next); err != nil {
			return cur, cur, err
		}
		if err = validGroup(next); err != nil {
			return cur, cur, err
		}
		if err = h.checkMembers(ctx, cur.Members, next.Members); err != nil {
			return cur, cur, err
		}
		next.Modified = h.now()
		saved, uerr := h.Dir.UpdateGroup(ctx, next)
		if errors.Is(uerr, state.ErrDirStale) {
			err = uerr
			continue
		}
		return cur, saved, uerr
	}
	return before, after, err
}

func (h *Handlers) checkMembers(ctx context.Context, old, next []string) error {
	for _, id := range next {
		if slices.Contains(old, id) {
			continue
		}
		_, ok, err := h.Dir.GetUser(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return badPatch("invalidValue", "unknown member "+strconv.Quote(id))
		}
	}
	return nil
}

func (h *Handlers) createUser(w http.ResponseWriter, r *http.Request) {
	var in userIn
	if !readBody(w, r, &in) {
		return
	}
	u := toState(in)
	if err := validUser(u); err != nil {
		h.fail(w, err)
		return
	}
	u.ID, u.Created, u.Modified = newID(), h.now(), h.now()
	saved, err := h.Dir.CreateUser(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	n := 0
	if !saved.Active {
		var subs []string
		n, subs = h.deprovision(saved)
		if saved, err = h.recordBlocked(r.Context(), saved, subs); err != nil {
			h.fail(w, err)
			return
		}
	}
	h.changed()
	if !h.audit(w, r, "scim.user.create", saved.ID, fmt.Sprintf("userName=%s active=%t sessions=%d", strconv.Quote(saved.UserName), saved.Active, n)) {
		return
	}
	w.Header().Set("Location", h.location("Users", saved.ID))
	writeJSON(w, http.StatusCreated, h.userDoc(saved))
}

func (h *Handlers) listUsers(w http.ResponseWriter, r *http.Request) {
	f, start, count, ok := h.listQuery(w, r, userFilterFields)
	if !ok {
		return
	}
	users, total, err := h.Dir.ListUsers(r.Context(), f, start-1, count)
	if err != nil {
		h.fail(w, err)
		return
	}
	docs := make([]userOut, 0, len(users))
	for _, u := range users {
		docs = append(docs, h.userDoc(u))
	}
	writeJSON(w, http.StatusOK, listOut{Schemas: []string{SchemaList}, TotalResults: total, StartIndex: start, ItemsPerPage: len(docs), Resources: docs})
}

func (h *Handlers) getUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u, ok, err := h.Dir.GetUser(r.Context(), id)
	switch {
	case err != nil:
		h.fail(w, err)
	case !ok || !validID(id):
		writeError(w, http.StatusNotFound, "", "User not found")
	default:
		writeJSON(w, http.StatusOK, h.userDoc(u))
	}
}

func (h *Handlers) finishUserWrite(w http.ResponseWriter, r *http.Request, action string, before, after state.DirUser) {
	h.changed()
	detail := fmt.Sprintf("userName=%s active=%t", strconv.Quote(after.UserName), after.Active)
	if !h.audit(w, r, action, after.ID, detail) {
		return
	}
	switch {
	case before.Active && !after.Active:
		n, subs := h.deprovision(before, after)
		var err error
		if after, err = h.recordBlocked(r.Context(), after, subs); err != nil {
			h.fail(w, err)
			return
		}
		if !h.audit(w, r, "scim.deprovision", after.ID, "sessions="+strconv.Itoa(n)) {
			return
		}
	case !before.Active && after.Active:
		h.reinstate(after)
		var err error
		if after, err = h.recordBlocked(r.Context(), after, nil); err != nil {
			h.fail(w, err)
			return
		}
		if !h.audit(w, r, "scim.user.reactivate", after.ID, "userName="+strconv.Quote(after.UserName)) {
			return
		}
	}
	writeJSON(w, http.StatusOK, h.userDoc(after))
}

func (h *Handlers) recordBlocked(ctx context.Context, u state.DirUser, subs []string) (state.DirUser, error) {
	_, saved, err := h.mutateUser(ctx, u.ID, func(cur *state.DirUser) error {
		if cur.Active {
			cur.Blocked = nil
			return nil
		}
		for _, s := range subs {
			if !slices.Contains(cur.Blocked, s) {
				cur.Blocked = append(cur.Blocked, s)
			}
		}
		return nil
	})
	return saved, err
}

func (h *Handlers) putUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in userIn
	if !validID(id) {
		writeError(w, http.StatusNotFound, "", "User not found")
		return
	}
	if !readBody(w, r, &in) {
		return
	}
	repl := toState(in)
	before, after, err := h.mutateUser(r.Context(), id, func(u *state.DirUser) error {
		u.UserName, u.ExternalID, u.DisplayName = repl.UserName, repl.ExternalID, repl.DisplayName
		u.GivenName, u.FamilyName, u.Emails, u.Active = repl.GivenName, repl.FamilyName, repl.Emails, repl.Active
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	h.finishUserWrite(w, r, "scim.user.update", before, after)
}

func (h *Handlers) patchUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req patchReq
	if !validID(id) {
		writeError(w, http.StatusNotFound, "", "User not found")
		return
	}
	if !readBody(w, r, &req) {
		return
	}
	before, after, err := h.mutateUser(r.Context(), id, func(u *state.DirUser) error { return applyUserOps(u, req.Operations) })
	if err != nil {
		h.fail(w, err)
		return
	}
	h.finishUserWrite(w, r, "scim.user.patch", before, after)
}

func (h *Handlers) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !validID(id) {
		writeError(w, http.StatusBadRequest, "invalidValue", "invalid id")
		return
	}
	u, ok, err := h.Dir.GetUser(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !ok {
		n := h.Auth.DeprovisionSubject(id)
		if h.audit(w, r, "scim.deprovision", id, "sessions="+strconv.Itoa(n)) {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	n, _ := h.deprovision(u)
	if _, err := h.Dir.DeleteUser(r.Context(), id); err != nil {
		h.fail(w, err)
		return
	}
	h.changed()
	if h.audit(w, r, "scim.user.delete", id, "userName="+strconv.Quote(u.UserName)) && h.audit(w, r, "scim.deprovision", id, "sessions="+strconv.Itoa(n)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func memberIDsOf(in []memberDoc) []string {
	out := make([]string, 0, len(in))
	for _, m := range in {
		if v := strings.TrimSpace(m.Value); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (h *Handlers) createGroup(w http.ResponseWriter, r *http.Request) {
	var in groupIn
	if !readBody(w, r, &in) {
		return
	}
	g := state.DirGroup{DisplayName: strings.TrimSpace(in.DisplayName), ExternalID: strings.TrimSpace(in.ExternalID), Members: memberIDsOf(in.Members)}
	if err := validGroup(g); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.checkMembers(r.Context(), nil, g.Members); err != nil {
		h.fail(w, err)
		return
	}
	g.ID, g.Created, g.Modified = newID(), h.now(), h.now()
	saved, err := h.Dir.CreateGroup(r.Context(), g)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.changed()
	if !h.audit(w, r, "scim.group.create", saved.ID, fmt.Sprintf("displayName=%s members=%d", strconv.Quote(saved.DisplayName), len(saved.Members))) {
		return
	}
	w.Header().Set("Location", h.location("Groups", saved.ID))
	writeJSON(w, http.StatusCreated, h.groupDoc(saved, true))
}

func withMembers(r *http.Request) bool {
	for _, a := range strings.Split(r.URL.Query().Get("excludedAttributes"), ",") {
		if strings.EqualFold(strings.TrimSpace(a), "members") {
			return false
		}
	}
	return true
}

func (h *Handlers) listGroups(w http.ResponseWriter, r *http.Request) {
	f, start, count, ok := h.listQuery(w, r, groupFilterFields)
	if !ok {
		return
	}
	groups, total, err := h.Dir.ListGroups(r.Context(), f, start-1, count)
	if err != nil {
		h.fail(w, err)
		return
	}
	members := withMembers(r)
	docs := make([]groupOut, 0, len(groups))
	for _, g := range groups {
		docs = append(docs, h.groupDoc(g, members))
	}
	writeJSON(w, http.StatusOK, listOut{Schemas: []string{SchemaList}, TotalResults: total, StartIndex: start, ItemsPerPage: len(docs), Resources: docs})
}

func (h *Handlers) getGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, ok, err := h.Dir.GetGroup(r.Context(), id)
	switch {
	case err != nil:
		h.fail(w, err)
	case !ok || !validID(id):
		writeError(w, http.StatusNotFound, "", "Group not found")
	default:
		writeJSON(w, http.StatusOK, h.groupDoc(g, withMembers(r)))
	}
}

func (h *Handlers) finishGroupWrite(w http.ResponseWriter, r *http.Request, action string, before, after state.DirGroup) {
	h.changed()
	added, removed := 0, 0
	for _, m := range after.Members {
		if !slices.Contains(before.Members, m) {
			added++
		}
	}
	for _, m := range before.Members {
		if !slices.Contains(after.Members, m) {
			removed++
		}
	}
	detail := fmt.Sprintf("displayName=%s added=%d removed=%d", strconv.Quote(after.DisplayName), added, removed)
	if h.audit(w, r, action, after.ID, detail) {
		writeJSON(w, http.StatusOK, h.groupDoc(after, withMembers(r)))
	}
}

func (h *Handlers) putGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in groupIn
	if !validID(id) {
		writeError(w, http.StatusNotFound, "", "Group not found")
		return
	}
	if !readBody(w, r, &in) {
		return
	}
	before, after, err := h.mutateGroup(r.Context(), id, func(g *state.DirGroup) error {
		g.DisplayName, g.ExternalID, g.Members = strings.TrimSpace(in.DisplayName), strings.TrimSpace(in.ExternalID), memberIDsOf(in.Members)
		return nil
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	h.finishGroupWrite(w, r, "scim.group.update", before, after)
}

func (h *Handlers) patchGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req patchReq
	if !validID(id) {
		writeError(w, http.StatusNotFound, "", "Group not found")
		return
	}
	if !readBody(w, r, &req) {
		return
	}
	before, after, err := h.mutateGroup(r.Context(), id, func(g *state.DirGroup) error { return applyGroupOps(g, req.Operations) })
	if err != nil {
		h.fail(w, err)
		return
	}
	h.finishGroupWrite(w, r, "scim.group.patch", before, after)
}

func (h *Handlers) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, ok, err := h.Dir.GetGroup(r.Context(), id)
	switch {
	case err != nil:
		h.fail(w, err)
		return
	case !ok || !validID(id):
		writeError(w, http.StatusNotFound, "", "Group not found")
		return
	}
	if _, err := h.Dir.DeleteGroup(r.Context(), id); err != nil {
		h.fail(w, err)
		return
	}
	h.changed()
	if h.audit(w, r, "scim.group.delete", id, fmt.Sprintf("displayName=%s members=%d", strconv.Quote(g.DisplayName), len(g.Members))) {
		w.WriteHeader(http.StatusNoContent)
	}
}
