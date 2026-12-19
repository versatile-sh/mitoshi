package server

import (
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	auditDefaultLimit = 100
	auditMaxLimit     = 500
	exportPageSize    = 1000
	maxExportRows     = 1000000
	maxCursorBytes    = 4096
)

var tenantPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

var errAuditInput = errors.New("invalid audit query")

type auditRow struct {
	Seq      int64     `json:"seq"`
	Tenant   string    `json:"tenant"`
	T        time.Time `json:"t"`
	Actor    string    `json:"actor"`
	Action   string    `json:"action"`
	Target   string    `json:"target"`
	Detail   string    `json:"detail,omitempty"`
	Decision string    `json:"decision,omitempty"`
	Prev     string    `json:"prev"`
	Hash     string    `json:"hash"`
}

func rowOf(e store.ChainedEntry) auditRow {
	return auditRow{
		Seq: e.Seq, Tenant: e.Tenant, T: e.T, Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail,
		Decision: store.AuditDecision(e.Detail), Prev: e.Prev, Hash: e.Hash,
	}
}

type auditPageView struct {
	Entries []auditRow `json:"entries"`
	Next    string     `json:"next,omitempty"`
	More    bool       `json:"more"`
}

func (s *Server) auditTenants() []string {
	seen := map[string]bool{systemTenant: true}
	for _, p := range s.opt.Repos {
		owner, _, _ := strings.Cut(strings.ToLower(p), "/")
		seen[owner] = true
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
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
		if !tenantPattern.MatchString(t) || n < 0 {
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

func (s *Server) auditAccess(w http.ResponseWriter, r *http.Request, actions ...Action) (User, []string, store.AuditScanner, bool) {
	sess, ok := s.liveSession(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return User{}, nil, nil, false
	}
	sc, canScan := s.deps.Store.(store.AuditScanner)
	if s.opt.Policy == nil || s.deps.Store == nil || !canScan {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return User{}, nil, nil, false
	}
	tenants := s.auditTenants()
	if t := r.URL.Query().Get("tenant"); t != "" {
		if !tenantPattern.MatchString(t) {
			writeProblem(w, r, http.StatusBadRequest, "invalid tenant")
			return User{}, nil, nil, false
		}
		t = strings.ToLower(t)
		if !slices.Contains(tenants, t) {
			writeProblem(w, r, http.StatusNotFound, "not found")
			return User{}, nil, nil, false
		}
		tenants = []string{t}
	}
	user := s.userOf(sess)
	var allowed []string
	for _, t := range tenants {
		granted := true
		for _, a := range actions {
			d := s.opt.Policy.Decide(subjectOf(user), Resource{Owner: t, Complete: true}, a)
			s.auditDecision(r.Context(), user, a, t, d)
			granted = granted && d.Allow
		}
		if granted {
			allowed = append(allowed, t)
		}
	}
	if len(allowed) == 0 {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return User{}, nil, nil, false
	}
	return user, allowed, sc, true
}

func (s *Server) handleAdminAudit(w http.ResponseWriter, r *http.Request) {
	_, tenants, sc, ok := s.auditAccess(w, r, ActionAdminAudit)
	if !ok {
		return
	}
	q := r.URL.Query()
	filter, err := parseAuditFilter(q)
	cursor, cerr := decodeAuditCursor(q.Get("cursor"))
	if err != nil || cerr != nil {
		writeProblem(w, r, http.StatusBadRequest, "invalid audit query")
		return
	}
	limit, ok := intParam(r, "limit", auditDefaultLimit, 1, auditMaxLimit)
	if !ok {
		writeProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	win, err := mergeAudit(r.Context(), sc, tenants, filter, cursor, q.Get("order") != "asc", limit)
	if err != nil {
		writeProblem(w, r, http.StatusBadGateway, "audit unavailable")
		return
	}
	view := auditPageView{Entries: make([]auditRow, 0, len(win.rows)), More: win.more}
	for _, e := range win.rows {
		view.Entries = append(view.Entries, rowOf(e))
	}
	if win.more {
		view.Next = encodeAuditCursor(win.next)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, view)
}

type chainReport struct {
	OK      bool                `json:"ok"`
	Tenants []store.ChainStatus `json:"tenants"`
}

func (s *Server) handleAdminAuditVerify(w http.ResponseWriter, r *http.Request) {
	_, tenants, sc, ok := s.auditAccess(w, r, ActionAdminAudit)
	if !ok {
		return
	}
	report := chainReport{OK: true, Tenants: make([]store.ChainStatus, 0, len(tenants))}
	for _, t := range tenants {
		st, err := store.VerifyAudit(r.Context(), sc, t)
		if err != nil {
			writeProblem(w, r, http.StatusBadGateway, "audit unavailable")
			return
		}
		report.OK = report.OK && st.OK
		report.Tenants = append(report.Tenants, st)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, report)
}

var exportColumns = []string{"tenant", "seq", "t", "actor", "action", "target", "detail", "decision", "prev", "hash"}

func csvCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func csvRecord(e auditRow) []string {
	return []string{
		e.Tenant, strconv.FormatInt(e.Seq, 10), e.T.UTC().Format(time.RFC3339Nano), csvCell(e.Actor), csvCell(e.Action),
		csvCell(e.Target), csvCell(e.Detail), e.Decision, e.Prev, e.Hash,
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

func (s *Server) handleAdminAuditExport(w http.ResponseWriter, r *http.Request) {
	user, tenants, sc, ok := s.auditAccess(w, r, ActionAdminAudit, ActionExport)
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
		writeProblem(w, r, http.StatusBadRequest, "invalid audit query")
		return
	}
	if !s.auditRequired(w, r, r.Context(), actorOf(user), "audit.export", "audit", exportSummary(q, format, tenants)) {
		return
	}
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Disposition", `attachment; filename="audit.`+format+`"`)
	var emit func(auditRow) error
	if format == "csv" {
		h.Set("Content-Type", "text/csv; charset=utf-8")
		cw := csv.NewWriter(w)
		_ = cw.Write(exportColumns)
		defer cw.Flush()
		emit = func(e auditRow) error { return cw.Write(csvRecord(e)) }
	} else {
		h.Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		emit = func(e auditRow) error { return enc.Encode(e) }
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

func (s *Server) governanceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/audit", s.handleAdminAudit)
	mux.HandleFunc("GET /api/admin/audit/verify", s.handleAdminAuditVerify)
	mux.HandleFunc("GET /api/admin/audit/export", s.handleAdminAuditExport)
	mux.HandleFunc("GET /api/admin/policy/rules", s.handlePolicyRules)
	mux.HandleFunc("POST /api/admin/policy/check", s.handlePolicyCheck)
	mux.HandleFunc("GET /api/admin/compliance", s.handleCompliance)
}
