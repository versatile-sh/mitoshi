package extension

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"text/template/parse"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxTemplate     = 64 << 10
	maxRendered     = 256 << 10
	maxSteps        = 50_000
	maxTemplateNest = 32

	contentJSON = "application/json"
	contentForm = "application/x-www-form-urlencoded"
	contentText = "text/plain"
)

type raw string

type badTemplate struct {
	line int
	why  string
}

func (e *badTemplate) Error() string { return e.why }

type template struct {
	text    string
	content string
	root    *parse.ListNode
}

var templateFuncs = map[string]int{
	"json": 1, "plain": 1, "clip": 2, "first": 2, "upper": 1, "lower": 1, "default": 2, "time": 2, "urlquery": 1, "len": 1,
	"eq": -2, "ne": 2, "lt": 2, "gt": 2, "not": 1, "and": -1, "or": -1,
}

func parseTemplate(text, content string) (*template, error) {
	if len(text) > maxTemplate {
		return nil, &badTemplate{1, fmt.Sprintf("the body holds more than %d KiB", maxTemplate>>10)}
	}
	kind, _, _ := strings.Cut(content, ";")
	switch kind = strings.ToLower(strings.TrimSpace(kind)); kind {
	case "":
		kind = contentJSON
	case contentJSON, contentForm, contentText:
	default:
		return nil, &badTemplate{1, "the header Content-Type must be " + contentJSON + ", " + contentForm + " or " + contentText}
	}
	names := map[string]any{}
	for name := range templateFuncs {
		names[name] = true
	}
	trees, err := parse.Parse("body", text, "{{", "}}", names)
	if err != nil {
		line, why, ok := strings.Cut(strings.TrimPrefix(err.Error(), "template: body:"), ": ")
		at, _ := strconv.Atoi(line)
		if !ok || at < 1 {
			at, why = 1, err.Error()
		}
		return nil, &badTemplate{at, why}
	}
	if len(trees) > 1 {
		return nil, &badTemplate{1, "define and block are not part of the template language"}
	}
	t := &template{text: text, content: kind}
	if tree := trees["body"]; tree != nil {
		t.root = tree.Root
	}
	return t, nil
}

type variable struct {
	name  string
	value any
}

type rendering struct {
	t     *template
	out   bytes.Buffer
	vars  []variable
	steps int
	depth int
}

func (t *template) render(data any) (out []byte, err error) {
	r := &rendering{t: t, vars: []variable{{"$", data}}}
	defer func() {
		switch bad := recover().(type) {
		case nil:
		case *badTemplate:
			out, err = nil, bad
		default:
			panic(bad)
		}
	}()
	if t.root != nil {
		r.list(t.root, data)
	}
	if t.content == contentJSON {
		var v any
		if err := json.Unmarshal(r.out.Bytes(), &v); err != nil {
			return nil, notJSON(r.out.Bytes(), err)
		}
	}
	return r.out.Bytes(), nil
}

func notJSON(b []byte, err error) error {
	why, bad := "the message is not valid JSON", (*json.SyntaxError)(nil)
	if len(bytes.TrimSpace(b)) == 0 {
		return &badTemplate{1, "the message is empty"}
	}
	if errors.As(err, &bad) {
		at := int(min(bad.Offset, int64(len(b))))
		why += " near " + strconv.Quote(textx.Clip(string(b[max(0, at-30):min(len(b), at+10)]), 40))
	}
	return &badTemplate{1, why}
}

func (r *rendering) fail(n parse.Node, format string, args ...any) {
	at := min(int(n.Position()), len(r.t.text))
	panic(&badTemplate{1 + strings.Count(r.t.text[:at], "\n"), fmt.Sprintf(format, args...)})
}

func (r *rendering) step(n parse.Node) {
	if r.steps++; r.steps > maxSteps {
		r.fail(n, "the template takes more than %d steps", maxSteps)
	}
}

func (r *rendering) list(l *parse.ListNode, dot any) {
	if l == nil {
		return
	}
	if r.depth++; r.depth > maxTemplateNest {
		r.fail(l, "the template is nested more than %d deep", maxTemplateNest)
	}
	defer func() { r.depth-- }()
	for _, n := range l.Nodes {
		r.step(n)
		switch n := n.(type) {
		case *parse.TextNode:
			r.write(n, string(n.Text))
		case *parse.CommentNode:
		case *parse.ActionNode:
			v := r.pipe(n.Pipe, dot)
			if len(n.Pipe.Decl) == 0 {
				r.write(n, r.escape(n, v))
			}
		case *parse.IfNode:
			r.scoped(func() {
				if v := r.pipe(n.Pipe, dot); truth(v) {
					r.list(n.List, dot)
				} else {
					r.list(n.ElseList, dot)
				}
			})
		case *parse.WithNode:
			r.scoped(func() {
				if v := r.pipe(n.Pipe, dot); truth(v) {
					r.list(n.List, v)
				} else {
					r.list(n.ElseList, dot)
				}
			})
		case *parse.RangeNode:
			r.scoped(func() { r.each(n, dot) })
		default:
			r.fail(n, "%s is not part of the template language", strings.Fields(strings.Trim(n.String(), "{}- "))[0])
		}
	}
}

func (r *rendering) scoped(do func()) {
	mark := len(r.vars)
	do()
	r.vars = r.vars[:mark]
}

func (r *rendering) each(n *parse.RangeNode, dot any) {
	v := r.pipe(&parse.PipeNode{NodeType: parse.NodePipe, Pos: n.Pipe.Pos, Cmds: n.Pipe.Cmds}, dot)
	items, ok := v.([]any)
	if !ok && v != nil {
		r.fail(n.Pipe, "range needs a list, such as .findings")
	}
	if len(items) == 0 {
		r.list(n.ElseList, dot)
		return
	}
	for i, it := range items {
		r.step(n)
		r.scoped(func() {
			switch d := n.Pipe.Decl; len(d) {
			case 1:
				r.vars = append(r.vars, variable{d[0].Ident[0], it})
			case 2:
				r.vars = append(r.vars, variable{d[0].Ident[0], int64(i)}, variable{d[1].Ident[0], it})
			}
			r.list(n.List, it)
		})
	}
}

func (r *rendering) write(n parse.Node, s string) {
	if r.out.Len()+len(s) > maxRendered {
		r.fail(n, "the message holds more than %d KiB", maxRendered>>10)
	}
	r.out.WriteString(s)
}

func (r *rendering) pipe(p *parse.PipeNode, dot any) any {
	var v any
	piped := false
	for _, c := range p.Cmds {
		r.step(c)
		v = r.command(c, dot, v, piped)
		piped = true
	}
	for _, d := range p.Decl {
		if p.IsAssign {
			r.fail(p, "a variable is set where it is declared and does not change")
		}
		r.vars = append(r.vars, variable{d.Ident[0], v})
	}
	return v
}

func (r *rendering) command(c *parse.CommandNode, dot, last any, piped bool) any {
	if id, ok := c.Args[0].(*parse.IdentifierNode); ok {
		args := make([]any, 0, len(c.Args))
		for _, a := range c.Args[1:] {
			args = append(args, r.value(a, dot))
		}
		if piped {
			args = append(args, last)
		}
		return r.call(id, args)
	}
	if len(c.Args) > 1 || piped {
		r.fail(c, "%s is not a function", c.Args[0])
	}
	return r.value(c.Args[0], dot)
}

func (r *rendering) value(n parse.Node, dot any) any {
	r.step(n)
	switch n := n.(type) {
	case *parse.DotNode:
		return dot
	case *parse.NilNode:
		return nil
	case *parse.BoolNode:
		return n.True
	case *parse.StringNode:
		return n.Text
	case *parse.NumberNode:
		switch {
		case n.IsInt:
			return n.Int64
		case n.IsFloat:
			return n.Float64
		}
		r.fail(n, "%s is not a number", n.Text)
	case *parse.FieldNode:
		return r.fields(n, dot, n.Ident)
	case *parse.VariableNode:
		for i := len(r.vars) - 1; i >= 0; i-- {
			if r.vars[i].name == n.Ident[0] {
				return r.fields(n, r.vars[i].value, n.Ident[1:])
			}
		}
		r.fail(n, "%s is not declared", n.Ident[0])
	case *parse.ChainNode:
		return r.fields(n, r.value(n.Node, dot), n.Field)
	case *parse.PipeNode:
		return r.pipe(n, dot)
	case *parse.IdentifierNode:
		return r.call(n, nil)
	}
	r.fail(n, "%s cannot be used here", n)
	return nil
}

func (r *rendering) fields(n parse.Node, v any, names []string) any {
	for _, name := range names {
		m, ok := v.(map[string]any)
		if !ok {
			r.fail(n, "%s: %s is not an object", n, name)
		}
		if v, ok = m[name]; !ok {
			r.fail(n, "%s: there is no field %s, there are %s", n, name, strings.Join(sortedKeys(m), ", "))
		}
	}
	return v
}

func (r *rendering) call(id *parse.IdentifierNode, args []any) any {
	want := templateFuncs[id.Ident]
	if want >= 0 && len(args) != want || want < 0 && len(args) < -want {
		r.fail(id, "%s takes %d values, got %d", id.Ident, max(want, -want), len(args))
	}
	number := func(i int) float64 {
		f, ok := numeric(args[i])
		if !ok {
			r.fail(id, "%s needs a number, got %s", id.Ident, kindOf(args[i]))
		}
		return f
	}
	switch id.Ident {
	case "json":
		b, err := json.Marshal(args[0])
		if err != nil {
			r.fail(id, "json cannot write this value")
		}
		return raw(b)
	case "plain":
		return mentions.Replace(textOf(args[0]))
	case "clip":
		return cut(textOf(args[1]), int(number(0)))
	case "first":
		items, ok := args[1].([]any)
		if !ok {
			r.fail(id, "first needs a list, got %s", kindOf(args[1]))
		}
		return items[:min(len(items), max(0, int(number(0))))]
	case "upper":
		return strings.ToUpper(textOf(args[0]))
	case "lower":
		return strings.ToLower(textOf(args[0]))
	case "default":
		if truth(args[1]) {
			return args[1]
		}
		return args[0]
	case "time":
		at, ok := args[1].(time.Time)
		if !ok {
			r.fail(id, "time needs a time such as .sent_at, got %s", kindOf(args[1]))
		}
		return at.UTC().Format(textx.Clip(textOf(args[0]), 100))
	case "urlquery":
		return url.QueryEscape(textOf(args[0]))
	case "len":
		if items, ok := args[0].([]any); ok {
			return int64(len(items))
		}
		return int64(utf8.RuneCountInString(textOf(args[0])))
	case "eq":
		for _, a := range args[1:] {
			if same(args[0], a) {
				return true
			}
		}
		return false
	case "ne":
		return !same(args[0], args[1])
	case "lt":
		return number(0) < number(1)
	case "gt":
		return number(0) > number(1)
	case "not":
		return !truth(args[0])
	}
	for _, a := range args {
		if truth(a) == (id.Ident == "or") {
			return a
		}
	}
	return args[len(args)-1]
}

func cut(s string, n int) string {
	n = max(n, 1)
	at := 0
	for i := range s {
		if n--; n == 0 {
			at = i
		}
		if n < 0 {
			return strings.TrimRight(s[:at], " ") + "…"
		}
	}
	return s
}

const noWidth = "\u200b"

var mentions = strings.NewReplacer("<", "<"+noWidth, "@", "@"+noWidth, "]", "]"+noWidth)

func truth(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case raw:
		return v != ""
	case int64:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case time.Time:
		return !v.IsZero()
	}
	return true
}

func numeric(v any) (float64, bool) {
	switch v := v.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

func same(a, b any) bool {
	x, ok := numeric(a)
	y, too := numeric(b)
	if ok && too {
		return x == y
	}
	return textOf(a) == textOf(b)
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "nothing"
	case []any:
		return "a list"
	case map[string]any:
		return "an object"
	case int64, float64:
		return "a number"
	case time.Time:
		return "a time"
	}
	return "text"
}

func textOf(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case raw:
		return string(v)
	case bool:
		return strconv.FormatBool(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case time.Time:
		return v.UTC().Format(time.RFC3339)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (r *rendering) escape(n parse.Node, v any) string {
	switch v := v.(type) {
	case raw:
		if r.t.content == contentJSON {
			return string(v)
		}
	case []any, map[string]any:
		r.fail(n, "%s is %s, take one of its fields or write it with json", n, kindOf(v))
	}
	s := textOf(v)
	switch r.t.content {
	case contentJSON:
		b, _ := json.Marshal(s)
		return string(b[1 : len(b)-1])
	case contentForm:
		return url.QueryEscape(s)
	}
	return strings.Map(func(c rune) rune {
		if c < ' ' && c != '\n' && c != '\t' || c == 0x7f {
			return -1
		}
		return c
	}, s)
}

func dataOf(v reflect.Value) any {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return dataOf(reflect.Zero(v.Type().Elem()))
		}
		return dataOf(v.Elem())
	case reflect.Struct:
		if at, ok := v.Interface().(time.Time); ok {
			return at
		}
		out := map[string]any{}
		for i := range v.NumField() {
			name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
			if name != "" && name != "-" {
				out[name] = dataOf(v.Field(i))
			}
		}
		return out
	case reflect.Slice:
		out := make([]any, v.Len())
		for i := range out {
			out[i] = dataOf(v.Index(i))
		}
		return out
	case reflect.String:
		return v.String()
	case reflect.Bool:
		return v.Bool()
	case reflect.Int, reflect.Int64:
		return v.Int()
	case reflect.Float64:
		return v.Float()
	}
	return nil
}
