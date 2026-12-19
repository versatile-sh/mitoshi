// Package mcp implements the mcp command: a read-only MCP server on stdio speaking newline-delimited JSON-RPC 2.0.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"
)

const (
	serverName   = "mitoshi"
	maxLineBytes = 4 << 20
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
	out   *json.Encoder
	track *tracker
}

type trackObserver struct{ t *tracker }

func (o trackObserver) Initialized(name, version, protocol string) {
	o.t.initialized(name, version, protocol)
}

func (o trackObserver) Called(tool string) { o.t.called(tool) }

func serve(ctx context.Context, in io.Reader, out io.Writer, b Backend, version string) error {
	return serveWith(ctx, in, out, b, version, nil)
}

func serveWith(ctx context.Context, in io.Reader, out io.Writer, b Backend, version string, rep Reporter) error {
	s := &server{core: NewCore(b, version), out: json.NewEncoder(out), track: newTracker(time.Now, rep)}
	defer s.track.close()
	lines := make(chan lineResult)
	stop := make(chan struct{})
	defer close(stop)
	go readLines(bufio.NewReaderSize(in, 64<<10), lines, stop)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case lr, ok := <-lines:
			if !ok {
				return nil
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
					return nil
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

func (s *server) handle(ctx context.Context, line []byte) error {
	resp := s.core.Handle(ctx, line, trackObserver{s.track})
	if resp == nil {
		return nil
	}
	return s.writeRaw(resp)
}

func (s *server) writeRaw(resp []byte) error {
	return s.out.Encode(json.RawMessage(resp))
}
