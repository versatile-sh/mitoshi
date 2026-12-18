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
	r := bufio.NewReaderSize(in, 64<<10)
	for {
		line, err := readLine(r)
		if len(line) > 0 {
			if werr := s.handle(ctx, line); werr != nil {
				return werr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(buf)+len(chunk) > maxLineBytes {
			return nil, errors.New("mcp: message too large")
		}
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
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
	return s.out.Encode(json.RawMessage(resp))
}
