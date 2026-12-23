// Package mcp implements the mcp command: a read-only MCP server on stdio speaking newline-delimited JSON-RPC 2.0.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
)

const (
	serverName   = "mitoshi"
	maxLineBytes = 4 << 20
	maxCalls     = 32
)

const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type server struct {
	core  *Core
	track *tracker

	mu     sync.Mutex
	out    *json.Encoder
	open   map[string]*call
	calls  sync.WaitGroup
	broken chan error
}

type call struct{ cancel context.CancelFunc }

type trackObserver struct{ t *tracker }

func (o trackObserver) Initialized(name, version, protocol string) {
	o.t.initialized(name, version, protocol)
}

func (o trackObserver) Called(tool string) { o.t.called(tool) }

func serve(ctx context.Context, in io.Reader, out io.Writer, b Backend, version string) error {
	return serveWith(ctx, in, out, b, version, nil)
}

func serveWith(ctx context.Context, in io.Reader, out io.Writer, b Backend, version string, rep Reporter) error {
	s := &server{core: NewCore(b, version), out: json.NewEncoder(out), track: newTracker(time.Now, rep), open: map[string]*call{}, broken: make(chan error, 1)}
	defer s.track.close()
	ctx, end := context.WithCancel(ctx)
	defer end()
	defer s.silence()
	lines := make(chan lineResult)
	stop := make(chan struct{})
	defer close(stop)
	go readLines(bufio.NewReaderSize(in, 64<<10), lines, stop)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-s.broken:
			return err
		case lr, ok := <-lines:
			if !ok {
				return s.finish(ctx)
			}
			if errors.Is(lr.err, errLineTooLong) {
				if werr := s.writeRaw(fail(json.RawMessage("null"), codeInvalidRequest, "message too large")); werr != nil {
					return werr
				}
				continue
			}
			if len(lr.line) > 0 {
				if werr := s.handle(ctx, lr.line); werr != nil {
					return werr
				}
			}
			if lr.err != nil {
				if errors.Is(lr.err, io.EOF) {
					return s.finish(ctx)
				}
				return lr.err
			}
		}
	}
}

var errLineTooLong = errors.New("mcp: message too large")

type lineResult struct {
	line []byte
	err  error
}

func readLines(r *bufio.Reader, out chan<- lineResult, stop <-chan struct{}) {
	defer close(out)
	for {
		line, err := readLine(r)
		select {
		case out <- lineResult{line: line, err: err}:
		case <-stop:
			return
		}
		if err != nil && !errors.Is(err, errLineTooLong) {
			return
		}
	}
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var buf []byte
	tooLong := false
	for {
		chunk, err := r.ReadSlice('\n')
		if !tooLong && len(buf)+len(chunk) > maxLineBytes {
			tooLong, buf = true, nil
		}
		if !tooLong {
			buf = append(buf, chunk...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if tooLong {
			if err != nil {
				return nil, err
			}
			return nil, errLineTooLong
		}
		return trimLine(buf), err
	}
}

func trimLine(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}

func (s *server) finish(ctx context.Context) error {
	answered := make(chan struct{})
	go func() {
		s.calls.Wait()
		close(answered)
	}()
	select {
	case <-answered:
	case <-ctx.Done():
		return ctx.Err()
	case err := <-s.broken:
		return err
	}
	select {
	case err := <-s.broken:
		return err
	default:
		return nil
	}
}

func (s *server) handle(ctx context.Context, line []byte) error {
	var req request
	_ = json.Unmarshal(line, &req)
	switch {
	case req.Method == "notifications/cancelled":
		s.forget(req.Params)
		return nil
	case req.Method == "tools/call" && len(req.ID) > 0:
		return s.begin(ctx, req.ID, line)
	}
	resp := s.core.Handle(ctx, line, trackObserver{s.track})
	if resp == nil {
		return nil
	}
	return s.writeRaw(resp)
}

func (s *server) begin(ctx context.Context, id json.RawMessage, line []byte) error {
	ctx, cancel := context.WithCancel(ctx)
	c := &call{cancel}
	s.mu.Lock()
	taken, full := s.open[string(id)] != nil, len(s.open) >= maxCalls
	if !taken && !full {
		s.open[string(id)] = c
	}
	s.mu.Unlock()
	switch {
	case taken:
		cancel()
		return s.writeRaw(fail(id, codeInvalidRequest, "a call with this id is still running"))
	case full:
		cancel()
		return s.writeRaw(fail(id, codeInternal, "too many calls are running; wait for one of them"))
	}
	s.calls.Go(func() {
		defer cancel()
		if err := s.answer(string(id), c, s.core.Handle(ctx, line, trackObserver{s.track})); err != nil {
			select {
			case s.broken <- err:
			default:
			}
		}
	})
	return nil
}

func (s *server) answer(id string, c *call, resp []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open[id] != c {
		return nil
	}
	delete(s.open, id)
	return s.out.Encode(json.RawMessage(resp))
}

func (s *server) silence() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.open)
}

func (s *server) forget(params json.RawMessage) {
	var p struct {
		ID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.open[string(p.ID)]; c != nil {
		c.cancel()
		delete(s.open, string(p.ID))
	}
}

func (s *server) writeRaw(resp []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out.Encode(json.RawMessage(resp))
}
