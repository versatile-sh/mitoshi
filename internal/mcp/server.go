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
	protocolVersion = "2025-06-18"
	serverName      = "mitoshi"
	maxLineBytes    = 4 << 20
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
	tools   *toolbox
	version string
	out     *json.Encoder
	track   *tracker
}

func serve(ctx context.Context, in io.Reader, out io.Writer, b backend, version string) error {
	return serveWith(ctx, in, out, b, version, nil)
}

func serveWith(ctx context.Context, in io.Reader, out io.Writer, b backend, version string, rep Reporter) error {
	s := &server{tools: newToolbox(b), version: version, out: json.NewEncoder(out), track: newTracker(time.Now, rep)}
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
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return s.fail(json.RawMessage("null"), codeParse, "parse error")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return s.fail(idOrNull(req.ID), codeInvalidRequest, "invalid request")
	}
	if len(req.ID) == 0 {
		return nil
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &p)
		s.track.initialized(p.ClientInfo.Name, p.ClientInfo.Version, p.ProtocolVersion)
		return s.reply(req.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": serverName, "version": s.version},
		})
	case "ping":
		return s.reply(req.ID, map[string]any{})
	case "tools/list":
		return s.reply(req.ID, map[string]any{"tools": s.tools.list()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			return s.fail(req.ID, codeInvalidParams, "invalid params")
		}
		res, ok := s.tools.call(ctx, p.Name, p.Arguments)
		if !ok {
			return s.fail(req.ID, codeInvalidParams, "unknown tool")
		}
		s.track.called(p.Name)
		return s.reply(req.ID, res)
	}
	return s.fail(req.ID, codeMethodNotFound, "method not found")
}

func idOrNull(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return json.RawMessage("null")
	}
	return id
}

func (s *server) reply(id json.RawMessage, result any) error {
	return s.out.Encode(response{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *server) fail(id json.RawMessage, code int, msg string) error {
	return s.out.Encode(response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}})
}
