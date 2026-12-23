package mcp

import (
	"context"
	"encoding/json"
	"maps"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

// Locator is a backend that works in a folder: it finds a run by more than its address, and knows what is meant when nothing is named.
// found is nil when word was the address or the number of a run, and otherwise tells the caller which run was taken.
type Locator interface {
	Locate(ctx context.Context, word string) (url string, found any, err error)
	Here(ctx context.Context) (repo string, err error)
}

const (
	anyRun   = "A run: its address or its number, a pull request as owner/name#12, or owner/name for its newest run."
	runHere  = anyRun + " Without it: the newest run of the branch that is checked out in the folder where this server was started."
	repoHere = "Repository as owner/name. Without it: the one of the folder where this server was started."
)

var located = map[string]struct {
	text     string
	optional bool
}{
	"url":   {runHere, true},
	"url_a": {"The run before. " + anyRun, false},
	"url_b": {"The run after. " + anyRun, false},
	"repo":  {repoHere, true},
}

func (e entry) located() entry {
	props, _ := e.info.InputSchema["properties"].(map[string]any)
	required, _ := e.info.InputSchema["required"].([]string)
	props = maps.Clone(props)
	must := []string{}
	for _, name := range required {
		arg, ok := located[name]
		if ok {
			props[name] = prop("string", arg.text)
			e.finds = append(e.finds, name)
		}
		if !ok || !arg.optional {
			must = append(must, name)
		}
	}
	if len(e.finds) == 0 {
		return e
	}
	schema := objectSchema(must, props)
	raw, err := json.Marshal(schema)
	if err != nil {
		panic("mcp: tool " + e.info.Name + " schema: " + err.Error())
	}
	if e.schema, err = provider.CompileSchema(raw); err != nil {
		panic("mcp: tool " + e.info.Name + ": " + err.Error())
	}
	e.info.InputSchema = schema
	return e
}

func locate(ctx context.Context, l Locator, names []string, raw json.RawMessage) (json.RawMessage, []any, error) {
	var args map[string]any
	if err := decode(raw, &args); err != nil {
		return nil, nil, err
	}
	var notes []any
	for _, name := range names {
		word, _ := args[name].(string)
		if name == "repo" {
			if word != "" {
				continue
			}
			repo, err := l.Here(ctx)
			if err != nil {
				return nil, nil, err
			}
			args[name] = repo
			continue
		}
		url, found, err := l.Locate(ctx, word)
		if err != nil {
			return nil, nil, err
		}
		args[name] = url
		if found != nil {
			notes = append(notes, found)
		}
	}
	out, err := json.Marshal(args)
	return out, notes, err
}
