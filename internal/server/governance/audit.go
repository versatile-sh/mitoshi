package governance

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/auditstream"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	auditDefaultLimit = 100
	auditMaxLimit     = 500
	exportPageSize    = 1000
	maxExportRows     = 1000000
	maxCursorBytes    = 4096
)

var errAuditInput = errors.New("invalid audit query")

// AuditRow is one audit entry as the API shows it. Name is the address of an actor who is only an id,
// while they are signed in and for a reader who may see who is; the entry itself never holds it.
type AuditRow struct {
	Seq      int64     `json:"seq"`
	Tenant   string    `json:"tenant"`
	T        time.Time `json:"t"`
	Actor    string    `json:"actor"`
	Name     string    `json:"name,omitempty"`
	Action   string    `json:"action"`
	Target   string    `json:"target"`
	Detail   string    `json:"detail,omitempty"`
	Decision string    `json:"decision,omitempty"`
	Prev     string    `json:"prev"`
	Hash     string    `json:"hash"`
}

func rowOf(e store.ChainedEntry) AuditRow {
	return AuditRow{
		Seq: e.Seq, Tenant: e.Tenant, T: e.T, Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail,
		Decision: store.AuditDecision(e.Detail), Prev: e.Prev, Hash: e.Hash,
	}
}

// AuditPageView is one page of audit rows.
type AuditPageView struct {
	Entries []AuditRow `json:"entries"`
	Next    string     `json:"next,omitempty"`
	More    bool       `json:"more"`
}

func parseAuditTime(v string, endOfDay bool) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return time.Time{}, errAuditInput
	}
	if endOfDay {
		t = t.Add(24 * time.Hour)
	}
	return t.UTC(), nil
}

func (s *Handlers) signedInNames(reader auth.User) map[string]string {
	if !s.G.SystemDecision(reader, rbac.ActionAdminAccess).Allow {
		return nil
	}
	names := map[string]string{}
	for _, u := range s.sessions.Auth.Users() {
		if u.Login == "" && u.Email != "" {
			names[u.Sub] = u.Email
		}
	}
	return names
}

func idsNamed(names map[string]string, part string) []string {
	var ids []string
	for id, name := range names {
		if part != "" && strings.Contains(strings.ToLower(name), strings.ToLower(part)) {
			ids = append(ids, id)
		}
	}
	return ids
}

func parseAuditFilter(q url.Values) (store.AuditFilter, error) {
	f := store.AuditFilter{Actor: q.Get("actor"), Action: q.Get("action"), Decision: q.Get("decision"), Target: q.Get("resource")}
	if f.Decision != "" && f.Decision != "allow" && f.Decision != "deny" {
		return f, errAuditInput
	}
	for _, v := range []string{f.Actor, f.Action, f.Target} {
		if len(v) > 200 {
			return f, errAuditInput
		}
	}
	var err error
	if f.Since, err = parseAuditTime(q.Get("since"), false); err != nil {
		return f, err
	}
	f.Until, err = parseAuditTime(q.Get("until"), true)
	return f, err
}

func encodeAuditCursor(pos map[string]int64) string {
	live := map[string]int64{}
	for t, n := range pos {
		if n != 0 {
			live[t] = n
		}
	}
	if len(live) == 0 {
		return ""
	}
	raw, _ := json.Marshal(live)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeAuditCursor(v string) (map[string]int64, error) {
	pos := map[string]int64{}
	if v == "" {
		return pos, nil
	}
	if len(v) > maxCursorBytes {
		return nil, errAuditInput
	}
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || json.Unmarshal(raw, &pos) != nil {
		return nil, errAuditInput
	}
	for t, n := range pos {
		if !rbac.TenantPattern.MatchString(t) || n < 0 {
			return nil, errAuditInput
		}
	}
	return pos, nil
}

type auditWindow struct {
	rows []store.ChainedEntry
	next map[string]int64
	more bool
}

func earlier(a, b store.ChainedEntry, desc bool) bool {
	if !a.T.Equal(b.T) {
		return a.T.Before(b.T) != desc
	}
	return a.Tenant < b.Tenant
}

func mergeAudit(ctx context.Context, sc store.AuditScanner, tenants []string, f store.AuditFilter, cursor map[string]int64, desc bool, limit int) (auditWindow, error) {
	type part struct {
		rows []store.ChainedEntry
		next int64
		more bool
	}
	parts := map[string]part{}
	for _, t := range tenants {
		rows, next, more, err := store.PageAudit(ctx, sc, t, f, cursor[t], desc, limit)
		if err != nil {
			return auditWindow{}, err
		}
		parts[t] = part{rows, next, more}
	}
	out := auditWindow{next: map[string]int64{}}
	idx := map[string]int{}
	for len(out.rows) < limit {
		best := ""
		for _, t := range tenants {
			p := parts[t]
			if idx[t] >= len(p.rows) {
				continue
			}
			if best == "" || earlier(p.rows[idx[t]], parts[best].rows[idx[best]], desc) {
				best = t
			}
		}
		if best == "" {
			break
		}
		out.rows = append(out.rows, parts[best].rows[idx[best]])
		idx[best]++
	}
	all := out.rows
	consumed := map[string]int{}
	last := map[string]int64{}
	for _, e := range all {
		consumed[e.Tenant]++
		last[e.Tenant] = e.Seq
	}
	for t, p := range parts {
		switch {
		case consumed[t] > 0:
			out.next[t] = last[t]
		case len(p.rows) == 0:
			out.next[t] = p.next
		default:
			out.next[t] = cursor[t]
		}
		if p.more || consumed[t] < len(p.rows) {
			out.more = true
		}
	}
	return out, nil
}

func (s *Handlers) auditAccess(w http.ResponseWriter, r *http.Request, actions ...rbac.Action) (auth.User, []string, store.AuditScanner, bool) {
	sess, ok := s.linkedSession(w, r)
	if !ok {
		return auth.User{}, nil, nil, false
	}
	sc, canScan := s.store.(store.AuditScanner)
	if s.policy == nil || s.store == nil || !canScan {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return auth.User{}, nil, nil, false
	}
	tenants := s.G.AuditTenants()
	if t := r.URL.Query().Get("tenant"); t != "" {
		if !rbac.TenantPattern.MatchString(t) {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid tenant")
			return auth.User{}, nil, nil, false
		}
		t = strings.ToLower(t)
		if !slices.Contains(tenants, t) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
			return auth.User{}, nil, nil, false
		}
		tenants = []string{t}
	}
	user := s.G.UserOf(sess)
	var allowed []string
	for _, t := range tenants {
		granted := true
		for _, a := range actions {
			d := s.policy.Decide(guard.SubjectOf(user), rbac.Resource{Owner: t, Complete: true}, a)
			s.G.AuditDecision(r.Context(), user, a, t, d)
			granted = granted && d.Allow
		}
		if granted {
			allowed = append(allowed, t)
			reach.AddTenant(r.Context(), t)
		}
	}
	if len(allowed) == 0 {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return auth.User{}, nil, nil, false
	}
	return user, allowed, sc, true
}

func (s *Handlers) handleAdminAudit(w http.ResponseWriter, r *http.Request) {
	user, tenants, sc, ok := s.auditAccess(w, r, rbac.ActionAdminAudit)
	if !ok {
		return
	}
	q := r.URL.Query()
	filter, err := parseAuditFilter(q)
	names := s.signedInNames(user)
	filter.Actors = idsNamed(names, filter.Actor)
	cursor, cerr := decodeAuditCursor(q.Get("cursor"))
	if err != nil || cerr != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid audit query")
		return
	}
	limit, ok := httpx.IntParam(r, "limit", auditDefaultLimit, 1, auditMaxLimit)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	win, err := mergeAudit(r.Context(), sc, tenants, filter, cursor, q.Get("order") != "asc", limit)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "audit unavailable")
		return
	}
	view := AuditPageView{Entries: make([]AuditRow, 0, len(win.rows)), More: win.more}
	for _, e := range win.rows {
		row := rowOf(e)
		row.Name = names[e.Actor]
		view.Entries = append(view.Entries, row)
	}
	if win.more {
		view.Next = encodeAuditCursor(win.next)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, view)
}

// ChainReport is the audit chain verification result.
type ChainReport struct {
	OK      bool                `json:"ok"`
	Tenants []store.ChainStatus `json:"tenants"`
}

func (s *Handlers) handleAdminAuditVerify(w http.ResponseWriter, r *http.Request) {
	_, tenants, sc, ok := s.auditAccess(w, r, rbac.ActionAdminAudit)
	if !ok {
		return
	}
	report := ChainReport{OK: true, Tenants: make([]store.ChainStatus, 0, len(tenants))}
	for _, t := range tenants {
		st, err := store.VerifyAudit(r.Context(), sc, t)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadGateway, "audit unavailable")
			return
		}
		report.OK = report.OK && st.OK
		report.Tenants = append(report.Tenants, st)
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, report)
}

// StreamsView is the answer of GET /api/admin/audit/streams: how far behind each stream of the audit log is.
type StreamsView struct {
	Streams []auditstream.Status `json:"streams"`
}

func (s *Handlers) handleAdminAuditStreams(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminGate(w, r, rbac.ActionAdminAudit); !ok {
		return
	}
	reach.AddAll(r.Context())
	list, err := s.streams.Look(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "audit unavailable")
		return
	}
	view := StreamsView{Streams: append([]auditstream.Status{}, list...)}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, view)
}

var exportColumns = []string{"tenant", "seq", "t", "actor", "action", "target", "detail", "decision", "prev", "hash"}

func csvRecord(e AuditRow) []string {
	return []string{
		e.Tenant, strconv.FormatInt(e.Seq, 10), e.T.UTC().Format(time.RFC3339Nano), httpx.CSVCell(e.Actor), httpx.CSVCell(e.Action),
		httpx.CSVCell(e.Target), httpx.CSVCell(e.Detail), e.Decision, e.Prev, e.Hash,
	}
}

func exportSummary(q url.Values, format string, tenants []string) string {
	parts := []string{"format=" + format, "tenants=" + strings.Join(tenants, ",")}
	for _, k := range []string{"actor", "action", "decision", "resource", "since", "until"} {
		if v := q.Get(k); v != "" {
			parts = append(parts, k+"="+strconv.Quote(v))
		}
	}
	return strings.Join(parts, " ")
}

const exportPageDeadline = 30 * time.Second

func (s *Handlers) handleAdminAuditExport(w http.ResponseWriter, r *http.Request) {
	user, tenants, sc, ok := s.auditAccess(w, r, rbac.ActionAdminAudit, rbac.ActionExport)
	if !ok {
		return
	}
	q := r.URL.Query()
	format := q.Get("format")
	if format == "" {
		format = "csv"
	}
	filter, err := parseAuditFilter(q)
	if err != nil || (format != "csv" && format != "ndjson") {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid audit query")
		return
	}
	filter.Actors = idsNamed(s.signedInNames(user), filter.Actor)
	if !s.G.Required(w, r, r.Context(), auth.ActorOf(user), "audit.export", "audit", exportSummary(q, format, tenants)) {
		return
	}
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Disposition", `attachment; filename="audit.`+format+`"`)
	var emit func(AuditRow) error
	if format == "csv" {
		h.Set("Content-Type", "text/csv; charset=utf-8")
		cw := csv.NewWriter(w)
		_ = cw.Write(exportColumns)
		defer cw.Flush()
		emit = func(e AuditRow) error { return cw.Write(csvRecord(e)) }
	} else {
		h.Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		emit = func(e AuditRow) error { return enc.Encode(e) }
	}
	total := 0
	for _, t := range tenants {
		var cursor int64
		for more := true; more; {
			_ = rc.SetWriteDeadline(time.Now().Add(exportPageDeadline))
			var rows []store.ChainedEntry
			if rows, cursor, more, err = store.PageAudit(r.Context(), sc, t, filter, cursor, false, exportPageSize); err != nil {
				panic(http.ErrAbortHandler)
			}
			for _, e := range rows {
				if total++; total > maxExportRows {
					panic(http.ErrAbortHandler)
				}
				if err := emit(rowOf(e)); err != nil {
					return
				}
			}
		}
	}
}
