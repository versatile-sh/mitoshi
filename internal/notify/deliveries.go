package notify

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxLog   = 200
	testNote = "This is a test message from Mitoshi. No run failed."
	testRepo = "mitoshi/test"
)

// The outcomes of a Delivery.
const (
	OutcomeSent    = "sent"
	OutcomeFailed  = "failed"
	OutcomeDropped = "dropped"
)

// Delivery is one message that a sink was given and what came of it. Error is a short reason without an address or an answer.
type Delivery struct {
	At        time.Time `json:"at"`
	Sink      string    `json:"sink"`
	Type      string    `json:"type"`
	Extension string    `json:"extension,omitempty"`
	Event     string    `json:"event"`
	Repo      string    `json:"repo,omitempty"`
	RunID     int64     `json:"run_id,omitempty"`
	Attempt   int       `json:"attempt,omitempty"`
	Workflow  string    `json:"workflow,omitempty"`
	Outcome   string    `json:"outcome"`
	Status    int       `json:"status,omitempty"`
	Tries     int       `json:"tries"`
	Millis    int64     `json:"ms"`
	Error     string    `json:"error,omitempty"`
}

// ErrNoSink reports that no sink has the name asked for.
var ErrNoSink = errors.New("there is no sink with this name")

func (n *Notifier) record(s *sink, j job, status, tries int, took time.Duration, err error) Delivery {
	d := deliveryOf(s, j)
	d.At, d.Status, d.Tries, d.Millis, d.Outcome = n.opt.Now().UTC(), status, tries, took.Milliseconds(), OutcomeSent
	if err != nil {
		d.Outcome, d.Error = OutcomeFailed, reason(err)
	}
	n.keep(d)
	return d
}

func (n *Notifier) dropped(s *sink, j job, event string) {
	n.opt.Logger.Warn("notification dropped: queue full", "sink", s.name, "event", event)
	d := deliveryOf(s, j)
	d.At, d.Outcome, d.Error = n.opt.Now().UTC(), OutcomeDropped, "the queue of the sink is full"
	n.keep(d)
}

func deliveryOf(s *sink, j job) Delivery {
	r := j.payload.Run
	d := Delivery{Sink: s.name, Type: s.spec.Type, Extension: s.spec.Extension, Event: j.kind, Repo: r.Repo, RunID: r.ID, Attempt: r.Attempt, Workflow: clip(r.Workflow, 200)}
	if j.payload.Event == EventTest {
		d.Event, d.Repo, d.RunID, d.Attempt, d.Workflow = EventTest, "", 0, 0, ""
	}
	return d
}

func (n *Notifier) keep(d Delivery) {
	n.mu.Lock()
	if len(n.log) >= maxLog {
		n.log = slices.Delete(n.log, 0, len(n.log)-maxLog+1)
	}
	n.log = append(n.log, d)
	n.mu.Unlock()
	if n.opt.OnDelivery != nil {
		n.opt.OnDelivery(d)
	}
}

// Recent returns the last messages, the newest first; it holds at most 200 and starts empty with the process.
func (n *Notifier) Recent() []Delivery {
	if n == nil {
		return []Delivery{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	out := append([]Delivery{}, n.log...)
	slices.Reverse(out)
	return out
}

func reason(err error) string {
	var status httpStatusError
	var dns *net.DNSError
	var authority x509.UnknownAuthorityError
	var host x509.HostnameError
	var expired x509.CertificateInvalidError
	var timeout net.Error
	switch {
	case errors.As(err, &status):
		return "the address answered HTTP " + strconv.Itoa(status.code)
	case errors.As(err, &dns):
		return "the name of the host was not found"
	case errors.As(err, &authority), errors.As(err, &host), errors.As(err, &expired):
		return "the certificate of the host is not trusted"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "the host refused the connection"
	case errors.Is(err, context.Canceled):
		return "the sink was removed or Mitoshi stopped"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return "no answer within " + strconv.Itoa(int(requestTimeout.Seconds())) + " s"
	case errors.Is(err, ErrBody), errors.Is(err, ErrUnusable):
		return clip(err.Error(), 300)
	}
	return "the request failed"
}

// ErrBody marks an error of the template of a message, and ErrUnusable one of a variable or a file; the page shows their text.
var (
	ErrBody     = errors.New("the message could not be written")
	ErrUnusable = errors.New("the sink cannot be used")
)

// Test sends one message to the sink called name, once, and returns what came of it; an alert of an incident service is closed again at once.
func (n *Notifier) Test(ctx context.Context, name string) (Delivery, error) {
	if n == nil {
		return Delivery{}, ErrNoSink
	}
	list := n.current()
	i := slices.IndexFunc(list, func(s *sink) bool { return s.name == name })
	if i < 0 {
		return Delivery{}, ErrNoSink
	}
	s, now := list[i], n.opt.Now()
	run := model.Run{Repo: testRepo, ID: 1, Attempt: 1, Workflow: "Test message", Title: testNote, Branch: "main", Conclusion: model.ConclusionSuccess}
	j := job{key: "test|" + s.id + "|" + strconv.FormatInt(now.UnixNano(), 10), kind: EventTest, payload: payloadOf(EventTest, model.RunView{Run: run}, nil, now)}
	j.payload.FindingsUnread = false
	if s.incident() {
		j.alert = alert{key: dedupKey("test", s.id), rule: EventTest, severity: model.SeverityLow, title: testNote}
	}
	d, err := n.try(ctx, s, j, 1)
	if s.incident() && err == nil {
		j.alert.resolve = true
		d, _ = n.try(ctx, s, j, 1)
	}
	return d, nil
}
