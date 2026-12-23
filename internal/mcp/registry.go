package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Data classes a tool result belongs to; an organization decides per class which tools are offered.
const (
	ClassRunMetadata = "run_metadata"
	ClassFindings    = "findings"
	ClassDiagnostics = "diagnostics"
	ClassLogExcerpts = "log_excerpts"
	ClassSamples     = "samples"
)

var dataClasses = map[string]bool{ClassRunMetadata: true, ClassFindings: true, ClassDiagnostics: true, ClassLogExcerpts: true, ClassSamples: true}

// Backend is whatever a transport reads through; a tool is offered only when the backend satisfies the interface the tool declares.
type Backend any

// Annotations describe a tool for callers that decide what to offer: whether it only reads, its data class and the web result kind that renders it.
type Annotations struct {
	ReadOnly  bool   `json:"read_only"`
	DataClass string `json:"data_class"`
	UIKind    string `json:"ui_kind"`
}

// ToolDef is the description of one tool as listed to a caller.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
	Annotations Annotations    `json:"annotations"`
}

// Spec is the data that defines a tool apart from its behaviour.
type Spec struct {
	Name        string
	Description string
	Schema      map[string]any
	Annotations Annotations
}

type entry struct {
	info   ToolDef
	schema *provider.Schema
	fits   func(Backend) bool
	finds  []string
	run    func(ctx context.Context, b Backend, args json.RawMessage) (any, error)
}

var registry struct {
	mu      sync.RWMutex
	entries []entry
}

// Register adds a tool whose behaviour needs a backend satisfying B; it panics on an invalid or duplicate spec so a bad tool fails at start-up.
func Register[B any](s Spec, run func(ctx context.Context, b B, args json.RawMessage) (any, error)) {
	if s.Name == "" || s.Description == "" || s.Schema == nil || run == nil {
		panic("mcp: incomplete tool spec " + s.Name)
	}
	if !dataClasses[s.Annotations.DataClass] {
		panic(fmt.Sprintf("mcp: tool %s has unknown data class %q", s.Name, s.Annotations.DataClass))
	}
	raw, err := json.Marshal(s.Schema)
	if err != nil {
		panic(fmt.Sprintf("mcp: tool %s schema: %v", s.Name, err))
	}
	compiled, err := provider.CompileSchema(raw)
	if err != nil {
		panic(fmt.Sprintf("mcp: tool %s: %v", s.Name, err))
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, e := range registry.entries {
		if e.info.Name == s.Name {
			panic("mcp: duplicate tool " + s.Name)
		}
	}
	registry.entries = append(registry.entries, entry{
		info:   ToolDef{Name: s.Name, Description: s.Description, InputSchema: s.Schema, Annotations: s.Annotations},
		schema: compiled,
		fits:   func(b Backend) bool { _, ok := b.(B); return ok },
		run: func(ctx context.Context, b Backend, args json.RawMessage) (any, error) {
			return run(ctx, b.(B), args)
		},
	})
}

type toolbox struct {
	b       Backend
	entries []entry
}

func newToolbox(b Backend) *toolbox {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	t := &toolbox{b: b}
	_, finds := b.(Locator)
	for _, e := range registry.entries {
		if !e.fits(b) {
			continue
		}
		if finds {
			e = e.located()
		}
		t.entries = append(t.entries, e)
	}
	return t
}

func (t *toolbox) infos() []ToolDef {
	out := make([]ToolDef, len(t.entries))
	for i, e := range t.entries {
		out[i] = e.info
	}
	return out
}

func (t *toolbox) list() []map[string]any {
	out := make([]map[string]any, len(t.entries))
	for i, e := range t.entries {
		out[i] = map[string]any{
			"name":        e.info.Name,
			"description": e.info.Description,
			"inputSchema": e.info.InputSchema,
			"annotations": map[string]any{"readOnlyHint": e.info.Annotations.ReadOnly, "openWorldHint": true},
		}
	}
	return out
}

func (t *toolbox) call(ctx context.Context, name string, args json.RawMessage) (CallResult, bool) {
	for _, e := range t.entries {
		if e.info.Name != name {
			continue
		}
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		v, notes, err := t.answer(ctx, e, args)
		if err != nil {
			return textResult(refusal(name, err), true), true
		}
		res := textResult(v, false)
		for _, note := range notes {
			res.Content = append(res.Content, textResult(note, false).Content...)
		}
		return res, true
	}
	return CallResult{}, false
}

func (t *toolbox) answer(ctx context.Context, e entry, args json.RawMessage) (v any, notes []any, err error) {
	if err := e.schema.Validate(args); err != nil {
		return nil, nil, badArgs("%v", err)
	}
	if len(e.finds) > 0 {
		if args, notes, err = locate(ctx, t.b.(Locator), e.finds, args); err != nil {
			return nil, nil, err
		}
	}
	v, err = e.run(ctx, t.b, args)
	return v, notes, err
}

func registered() []entry {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	return append([]entry(nil), registry.entries...)
}

type publicError struct{ msg string }

func (e publicError) Error() string { return e.msg }

func badArgs(format string, a ...any) error { return publicError{msg: fmt.Sprintf(format, a...)} }

type choicesError struct {
	error
	names []string
}

func (e choicesError) Unwrap() error { return e.error }

func refusal(tool string, err error) map[string]any {
	out := map[string]any{"error": publicMessage(tool, err)}
	var c choicesError
	if errors.As(err, &c) {
		out["untrusted"], out["notice"] = map[string]any{"names": clipAll(c.names, maxNames, clipLine)}, UntrustedNotice
	}
	return out
}

func publicMessage(tool string, err error) string {
	var pe publicError
	var said *github.Explanation
	switch {
	case errors.As(err, &pe):
		return pe.msg
	case errors.As(err, &said):
		return said.Text
	case errors.Is(err, context.DeadlineExceeded):
		return "the request timed out"
	case errors.Is(err, context.Canceled):
		return "the request was canceled"
	case errors.Is(err, model.ErrLogNotReady), errors.Is(err, model.ErrLogGone), errors.Is(err, model.ErrLogNotCached):
		return err.Error()
	}
	slog.Warn("mcp tool failed", "tool", tool, "error", err)
	return "the backend could not complete the request"
}
