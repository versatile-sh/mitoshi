package auditstream

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/store"
)

// GapAction is the action of the record that a stream adds when rows are missing between two that it sends.
const GapAction = "audit.stream.gap"

const (
	maxField  = 8 << 10
	timeShape = "2006-01-02T15:04:05.000000Z"
)

// Record is one audit row on its way out. Prev is the hash of the row before it in the chain of its tenant, so a reader sees a gap.
type Record struct {
	Server   string    `json:"server,omitempty"`
	Tenant   string    `json:"tenant"`
	Seq      int64     `json:"seq,omitempty"`
	T        time.Time `json:"-"`
	Time     string    `json:"t"`
	Actor    string    `json:"actor"`
	Action   string    `json:"action"`
	Target   string    `json:"target,omitempty"`
	Detail   string    `json:"detail,omitempty"`
	Decision string    `json:"decision,omitempty"`
	Prev     string    `json:"prev,omitempty"`
	Hash     string    `json:"hash,omitempty"`
	ActorRef string    `json:"actor_ref,omitempty"`
	Clipped  bool      `json:"clipped,omitempty"`
}

func clip(v string) (string, bool) {
	if len(v) <= maxField {
		return v, false
	}
	cut := maxField
	for cut > 0 && !utf8.RuneStart(v[cut]) {
		cut--
	}
	return v[:cut], true
}

func recordOf(server string, e store.ChainedEntry) Record {
	r := Record{
		Server: server, Tenant: e.Tenant, Seq: e.Seq, T: e.T, Time: e.T.UTC().Format(timeShape), Actor: e.Actor, Action: e.Action, Target: e.Target, Detail: e.Detail,
		Decision: store.AuditDecision(e.Detail), Prev: e.Prev, Hash: e.Hash, ActorRef: e.ActorRef,
	}
	for _, field := range []*string{&r.Actor, &r.Action, &r.Target, &r.Detail} {
		text, cut := clip(*field)
		*field, r.Clipped = text, r.Clipped || cut
	}
	return r
}

func gapOf(server, tenant, detail, prev string, now time.Time) Record {
	return Record{Server: server, Tenant: tenant, T: now, Time: now.UTC().Format(timeShape), Actor: "mitoshi", Action: GapAction, Detail: detail, Prev: prev}
}

func (r Record) refused() bool {
	return r.Decision == "deny" || r.Action == GapAction || strings.HasSuffix(r.Action, ".refused") || strings.HasSuffix(r.Action, ".denied") || strings.HasSuffix(r.Action, ".failed")
}

func (r Record) text() []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(r)
	return bytes.TrimRight(b.Bytes(), "\n")
}
