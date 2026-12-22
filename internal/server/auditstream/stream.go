package auditstream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	batchRows  = 100
	pollEvery  = time.Second
	lookEvery  = 15 * time.Second
	firstWait  = time.Second
	longWait   = time.Minute
	stateEvery = 30 * time.Second
	settleTime = 5 * time.Second
	stateRow   = "*"
	maxNote    = 300
)

// Sink takes batches of records, in order; Send returns nil only when the other side has the whole batch.
// Syslog has no answer to say so: there a batch counts once its connection still stands a few seconds later.
type Sink interface {
	Send(ctx context.Context, batch []Record) error
	Close()
}

type unsure interface {
	Standing() bool
}

type pendingMark struct {
	tenant string
	mark   store.AuditMark
	at     time.Time
}

// Options wire a Streamer. Token reads the current token of a stream, and Note writes an entry of the server's own audit log.
type Options struct {
	Tail   store.AuditTail
	Specs  []Spec
	Server string
	Token  func(id string) string
	Log    *slog.Logger
	Now    func() time.Time
	Note   func(ctx context.Context, action, detail string)
}

// Streamer sends the audit log to every configured stream.
type Streamer struct {
	tail    store.AuditTail
	now     func() time.Time
	streams []*stream

	mu     sync.Mutex
	looked []Status
}

type stream struct {
	tail   store.AuditTail
	now    func() time.Time
	spec   Spec
	server string
	log    *slog.Logger
	note   func(ctx context.Context, action, detail string)
	open   func() (Sink, error)
	poll   time.Duration
	first  time.Duration
	settle time.Duration

	sink     Sink
	pending  []pendingMark
	rows     int
	reported time.Time
	problem  string

	count struct {
		sync.Mutex
		sent, gaps, failures, refused uint64
	}
}

// New prepares the streams of o; it reads the certificates once, so that a wrong path stops the start and not the first record.
func New(o Options) (*Streamer, error) {
	if err := ValidateAll(o.Specs); err != nil {
		return nil, err
	}
	s := &Streamer{tail: o.Tail, now: o.Now}
	if s.now == nil {
		s.now = time.Now
	}
	for _, spec := range o.Specs {
		if _, err := spec.tlsConfig(); err != nil {
			return nil, fmt.Errorf("audit stream %s: %w", spec.ID, err)
		}
		one := &stream{tail: s.tail, now: s.now, spec: spec, server: o.Server, log: o.Log, note: o.Note, rows: batchRows, poll: pollEvery, first: firstWait, settle: settleTime}
		one.open = func() (Sink, error) {
			if spec.Kind == KindSyslog {
				return newSyslog(spec.Address, o.Server, spec.tlsConfig), nil
			}
			tr, err := spec.transport()
			if err != nil {
				return nil, err
			}
			return newHTTPSink(spec, func() string { return o.Token(spec.ID) }, tr), nil
		}
		s.streams = append(s.streams, one)
	}
	return s, nil
}

// Run sends until ctx ends; one process at a time should run it. Two at once send some rows twice and lose none.
func (s *Streamer) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	for _, one := range s.streams {
		wg.Go(func() { one.run(ctx) })
	}
	wg.Wait()
	return nil
}

func (s *stream) run(ctx context.Context) {
	defer func() {
		if s.sink != nil {
			s.sink.Close()
			s.sink = nil
		}
	}()
	wait := s.first
	for ctx.Err() == nil {
		moved, err := s.pass(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			d := wait
			var answer answerError
			if errors.As(err, &answer) {
				d = max(d, answer.after)
				if answer.tooLarge() && s.rows > 1 {
					s.rows, d = s.rows/2, 0
				}
			}
			s.failed(ctx, err)
			if !pause(ctx, d+time.Duration(rand.Int64N(int64(d/5)+1))) {
				return
			}
			wait = min(wait*2, longWait)
		default:
			wait = s.first
			s.worked(ctx)
			if !moved && !pause(ctx, s.poll) {
				return
			}
		}
	}
}

func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (s *stream) begin(ctx context.Context, heads map[string]store.AuditHead) error {
	from := s.spec.From
	if from == "" {
		from = FromNow
	}
	if from == FromNow {
		for tenant, h := range heads {
			if _, err := s.tail.MarkAudit(ctx, s.spec.ID, tenant, 0, store.AuditMark{Seq: h.Seq, Hash: h.Hash, At: s.now()}); err != nil {
				return err
			}
		}
	}
	if _, err := s.tail.MarkAudit(ctx, s.spec.ID, stateRow, 0, store.AuditMark{At: s.now()}); err != nil {
		return err
	}
	if s.note != nil {
		s.note(ctx, "audit.stream.added", fmt.Sprintf("stream=%s kind=%s target=%s from=%s", s.spec.ID, s.spec.Kind, s.spec.Target(), from))
	}
	return nil
}

func (s *stream) pass(ctx context.Context) (bool, error) {
	heads, err := s.tail.AuditHeads(ctx)
	if err != nil {
		return false, fmt.Errorf("the audit log cannot be read: %w", err)
	}
	marks, err := s.tail.AuditMarks(ctx, s.spec.ID)
	if err != nil {
		return false, fmt.Errorf("the marks cannot be read: %w", err)
	}
	if _, begun := marks[stateRow]; !begun {
		return true, s.begin(ctx, heads)
	}
	if err := s.confirm(ctx, marks); err != nil {
		return false, err
	}
	moved := false
	for _, tenant := range slices.Sorted(maps.Keys(heads)) {
		h, m := heads[tenant], s.position(tenant, marks[tenant])
		if h.Seq == m.Seq && h.Hash == m.Hash {
			continue
		}
		if err := s.advance(ctx, tenant, h, m); err != nil {
			return moved, err
		}
		moved = true
	}
	return moved, nil
}

func (s *stream) position(tenant string, stored store.AuditMark) store.AuditMark {
	for _, p := range slices.Backward(s.pending) {
		if p.tenant == tenant {
			return p.mark
		}
	}
	return stored
}

func (s *stream) confirm(ctx context.Context, marks map[string]store.AuditMark) error {
	u, ok := s.sink.(unsure)
	if !ok {
		return nil
	}
	if !u.Standing() {
		again := len(s.pending) > 0
		s.pending = nil
		s.sink.Close()
		if again {
			return errClosed
		}
		return nil
	}
	due := map[string]store.AuditMark{}
	for len(s.pending) > 0 && time.Since(s.pending[0].at) >= s.settle {
		due[s.pending[0].tenant] = s.pending[0].mark
		s.pending = s.pending[1:]
	}
	for tenant, m := range due {
		if err := s.keep(ctx, tenant, marks[tenant].Seq, m); err != nil {
			return err
		}
		marks[tenant] = m
	}
	return nil
}

func (s *stream) keep(ctx context.Context, tenant string, was int64, m store.AuditMark) error {
	m.At = s.now()
	kept, err := s.tail.MarkAudit(ctx, s.spec.ID, tenant, was, m)
	if err != nil {
		return fmt.Errorf("the mark cannot be kept: %w", err)
	}
	if !kept {
		s.log.Info("another replica moved the audit stream", "stream", s.spec.ID, "tenant", tenant)
	}
	return nil
}

func (s *stream) advance(ctx context.Context, tenant string, h store.AuditHead, m store.AuditMark) error {
	if h.Seq <= m.Seq {
		gap := gapOf(s.server, tenant, fmt.Sprintf("the chain starts again at row %d after row %d was sent; what follows may repeat rows", h.Seq, m.Seq), m.Hash, s.now())
		return s.deliver(ctx, tenant, m, []Record{gap}, store.AuditMark{}, true)
	}
	rows, err := s.tail.ScanAudit(ctx, tenant, m.Seq, false, s.rows)
	if err != nil {
		return fmt.Errorf("the audit log cannot be read: %w", err)
	}
	if len(rows) == 0 {
		gap := gapOf(s.server, tenant, fmt.Sprintf("the rows after %d up to %d were removed before they were sent", m.Seq, h.Seq), m.Hash, s.now())
		return s.deliver(ctx, tenant, m, []Record{gap}, store.AuditMark{Seq: h.Seq, Hash: h.Hash}, true)
	}
	batch := make([]Record, 0, len(rows)+1)
	gap := m.Hash != "" && rows[0].Prev != m.Hash
	if gap {
		batch = append(batch, gapOf(s.server, tenant, fmt.Sprintf("the rows between %d and %d are missing", m.Seq, rows[0].Seq), m.Hash, s.now()))
	}
	for _, e := range rows {
		batch = append(batch, recordOf(s.server, e))
	}
	last := rows[len(rows)-1]
	return s.deliver(ctx, tenant, m, batch, store.AuditMark{Seq: last.Seq, Hash: last.Hash}, gap)
}

func (s *stream) deliver(ctx context.Context, tenant string, was store.AuditMark, batch []Record, next store.AuditMark, gap bool) error {
	if s.sink == nil {
		sink, err := s.open()
		if err != nil {
			return err
		}
		s.sink = sink
	}
	err := s.sink.Send(ctx, batch)
	var refused refusedError
	if errors.As(err, &refused) {
		s.log.Warn("audit records refused", "stream", s.spec.ID, "tenant", tenant, "records", refused.n, "up_to_seq", next.Seq)
		s.count.Lock()
		s.count.refused += uint64(max(refused.n, 0))
		s.count.Unlock()
		err = nil
	}
	if err != nil {
		s.pending = nil
		return err
	}
	if gap {
		s.log.Warn("audit stream has a gap", "stream", s.spec.ID, "tenant", tenant, "detail", batch[0].Detail)
	}
	s.count.Lock()
	s.count.sent += uint64(len(batch))
	if gap {
		s.count.gaps++
	}
	s.count.Unlock()
	if _, ok := s.sink.(unsure); ok {
		s.pending = append(s.pending, pendingMark{tenant, next, time.Now()})
		return nil
	}
	return s.keep(ctx, tenant, was.Seq, next)
}

func (s *stream) failed(ctx context.Context, err error) {
	s.count.Lock()
	s.count.failures++
	s.count.Unlock()
	text, _ := clip(err.Error())
	text = text[:min(len(text), maxNote)]
	if text == s.problem {
		return
	}
	s.problem = text
	s.log.Warn("audit stream is waiting", "stream", s.spec.ID, "target", s.spec.Target(), "err", text)
	_, _ = s.tail.MarkAudit(ctx, s.spec.ID, stateRow, 0, store.AuditMark{At: s.now(), Note: text})
}

func (s *stream) worked(ctx context.Context) {
	now := s.now()
	if s.problem == "" && now.Sub(s.reported) < stateEvery {
		return
	}
	if s.problem != "" {
		s.log.Info("audit stream goes on", "stream", s.spec.ID, "target", s.spec.Target())
	}
	s.problem, s.reported = "", now
	_, _ = s.tail.MarkAudit(ctx, s.spec.ID, stateRow, 0, store.AuditMark{At: now})
}

// The states of a stream.
const (
	StateOnTime  = "on_time"
	StateBehind  = "behind"
	StateFailing = "failing"
	StateWaiting = "not_started"
)

const lateAfter = time.Minute

// Status says how one stream does. Rows and Seconds are how far behind it is; Rows stops at store.AuditBacklogCap.
type Status struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Target   string     `json:"target"`
	State    string     `json:"state"`
	Rows     int        `json:"behind_rows"`
	Seconds  int64      `json:"behind_seconds"`
	LastSent *time.Time `json:"last_sent,omitempty"`
	Since    *time.Time `json:"since,omitempty"`
	Error    string     `json:"error,omitempty"`
}

// Look reads how far behind each stream is; every replica can ask, also one that does not send.
func (s *Streamer) Look(ctx context.Context) ([]Status, error) {
	if s == nil {
		return nil, nil
	}
	heads, err := s.tail.AuditHeads(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]Status, 0, len(s.streams))
	for _, one := range s.streams {
		marks, err := s.tail.AuditMarks(ctx, one.spec.ID)
		if err != nil {
			return nil, err
		}
		st := Status{ID: one.spec.ID, Kind: one.spec.Kind, Target: one.spec.Target(), State: StateOnTime}
		state, begun := marks[stateRow]
		if !begun {
			st.State = StateWaiting
			out = append(out, st)
			continue
		}
		for tenant, h := range heads {
			m := marks[tenant]
			if m.Seq > 0 && (st.LastSent == nil || m.At.After(*st.LastSent)) {
				at := m.At
				st.LastSent = &at
			}
			if h.Seq == m.Seq && h.Hash == m.Hash {
				continue
			}
			late, err := s.tail.AuditBacklog(ctx, tenant, m.Seq)
			if err != nil {
				return nil, err
			}
			st.Rows = min(st.Rows+late.Rows, store.AuditBacklogCap)
			if late.Rows > 0 {
				st.Seconds = max(st.Seconds, int64(now.Sub(late.Oldest)/time.Second))
			}
		}
		switch {
		case state.Note != "":
			at := state.At
			st.State, st.Error, st.Since = StateFailing, state.Note, &at
		case st.Seconds >= int64(lateAfter/time.Second):
			st.State = StateBehind
		}
		out = append(out, st)
	}
	s.mu.Lock()
	s.looked = out
	s.mu.Unlock()
	return out, nil
}

// Watch keeps the figures of WriteMetrics current until ctx ends.
func (s *Streamer) Watch(ctx context.Context) {
	for s != nil && len(s.streams) > 0 {
		lctx, cancel := context.WithTimeout(ctx, lookEvery)
		_, _ = s.Look(lctx)
		cancel()
		if !pause(ctx, lookEvery) {
			return
		}
	}
}

// WriteMetrics writes the Prometheus text of the streams.
func (s *Streamer) WriteMetrics(w io.Writer) {
	if s == nil || len(s.streams) == 0 {
		return
	}
	s.mu.Lock()
	looked := s.looked
	s.mu.Unlock()
	gauge := func(name, help string, of func(Status) int64) {
		_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
		for _, st := range looked {
			_, _ = fmt.Fprintf(w, "%s{stream=%q} %d\n", name, st.ID, of(st))
		}
	}
	gauge("mitoshi_audit_stream_behind_rows", "Audit rows that a stream has not sent yet, counted up to 10000.", func(st Status) int64 { return int64(st.Rows) })
	gauge("mitoshi_audit_stream_behind_seconds", "Age of the oldest audit row that a stream has not sent yet.", func(st Status) int64 { return st.Seconds })
	gauge("mitoshi_audit_stream_failing", "1 while the other side of a stream does not take records.", func(st Status) int64 {
		if st.State == StateFailing {
			return 1
		}
		return 0
	})
	type counts struct{ sent, gaps, failures, refused uint64 }
	all := make([]counts, len(s.streams))
	for i, one := range s.streams {
		one.count.Lock()
		all[i] = counts{one.count.sent, one.count.gaps, one.count.failures, one.count.refused}
		one.count.Unlock()
	}
	counter := func(name, help string, of func(counts) uint64) {
		_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n", name, help, name)
		for i, one := range s.streams {
			_, _ = fmt.Fprintf(w, "%s{stream=%q} %d\n", name, one.spec.ID, of(all[i]))
		}
	}
	counter("mitoshi_audit_stream_sent_total", "Audit records that this process sent.", func(c counts) uint64 { return c.sent })
	counter("mitoshi_audit_stream_gaps_total", "Gap records that this process sent, because audit rows were missing.", func(c counts) uint64 { return c.gaps })
	counter("mitoshi_audit_stream_failures_total", "Attempts of this process that the other side did not take.", func(c counts) uint64 { return c.failures })
	counter("mitoshi_audit_stream_refused_total", "Audit records that the other side refused for good.", func(c counts) uint64 { return c.refused })
}
