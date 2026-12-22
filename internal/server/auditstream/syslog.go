package auditstream

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	facilityAudit = 13
	severityWarn  = 4
	severityInfo  = 6
	dialTimeout   = 10 * time.Second
	sendTimeout   = 15 * time.Second
	pollUnsent    = 10 * time.Millisecond
)

type syslogSink struct {
	address string
	host    string
	config  func() (*tls.Config, error)
	conn    *tls.Conn
	gone    chan struct{}
}

func newSyslog(address, host string, config func() (*tls.Config, error)) *syslogSink {
	return &syslogSink{address: address, host: headerText(host, 255), config: config}
}

func headerText(v string, limit int) string {
	v = strings.Map(func(r rune) rune {
		if r < 33 || r > 126 {
			return -1
		}
		return r
	}, v)
	if v == "" {
		return "-"
	}
	return v[:min(len(v), limit)]
}

func (s *syslogSink) frame(out []byte, r Record) []byte {
	severity := severityInfo
	if r.refused() {
		severity = severityWarn
	}
	line := fmt.Appendf(nil, "<%d>1 %s %s mitoshi - audit - ", facilityAudit*8+severity, r.Time, s.host)
	line = append(line, r.text()...)
	out = strconv.AppendInt(out, int64(len(line)), 10)
	return append(append(out, ' '), line...)
}

var errClosed = errors.New("the other side closed the connection")

// Standing reports whether the connection that carried the last batches is still open.
func (s *syslogSink) Standing() bool {
	if s.conn == nil {
		return false
	}
	select {
	case <-s.gone:
		return false
	default:
		return true
	}
}

func (s *syslogSink) connect(ctx context.Context) error {
	if s.conn != nil {
		if !s.Standing() {
			return errClosed
		}
		return nil
	}
	cfg, err := s.config()
	if err != nil {
		return err
	}
	dctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	raw, err := (&tls.Dialer{NetDialer: &net.Dialer{KeepAlive: 30 * time.Second}, Config: cfg}).DialContext(dctx, "tcp", s.address)
	if err != nil {
		return fmt.Errorf("connection refused or not trusted: %w", err)
	}
	conn, ok := raw.(*tls.Conn)
	if !ok {
		_ = raw.Close()
		return errors.New("the connection is not TLS")
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_, _ = io.Copy(io.Discard, conn)
	}()
	s.conn, s.gone = conn, gone
	return nil
}

func (s *syslogSink) Send(ctx context.Context, batch []Record) error {
	if err := s.connect(ctx); err != nil {
		s.Close()
		return err
	}
	var out []byte
	for _, r := range batch {
		out = s.frame(out, r)
	}
	deadline := time.Now().Add(sendTimeout)
	_ = s.conn.SetWriteDeadline(deadline)
	if _, err := s.conn.Write(out); err != nil {
		s.Close()
		return errors.New("the connection broke while sending")
	}
	if err := s.taken(ctx, deadline); err != nil {
		s.Close()
		return err
	}
	return nil
}

func (s *syslogSink) taken(ctx context.Context, deadline time.Time) error {
	tick := time.NewTicker(pollUnsent)
	defer tick.Stop()
	for {
		left, known := unacked(s.conn.NetConn())
		if !known || left == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("the other side does not confirm what was sent")
		}
		select {
		case <-s.gone:
			return errClosed
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func (s *syslogSink) Close() {
	if s.conn != nil {
		_ = s.conn.Close()
		<-s.gone
	}
	s.conn, s.gone = nil, nil
}
