package query

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const serverPackages = "github.com/versatile-sh/mitoshi/internal/server"

type function struct {
	folder  string
	imports map[string]string
	decl    *ast.FuncDecl
}

type source struct {
	functions map[string]map[string][]function
	constants map[string]map[string]ast.Expr
	routes    map[string][]handler
	names     map[*ast.FuncDecl]map[string]bool
	limits    map[*ast.FuncDecl]map[string]int
}

type handler struct {
	at function
	of ast.Expr
}

func readSource(t *testing.T) *source {
	t.Helper()
	s := &source{
		functions: map[string]map[string][]function{}, constants: map[string]map[string]ast.Expr{}, routes: map[string][]handler{},
		names: map[*ast.FuncDecl]map[string]bool{}, limits: map[*ast.FuncDecl]map[string]int{},
	}
	files := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err == nil {
			s.add(filepath.ToSlash(filepath.Dir(path)), file)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *source) add(folder string, file *ast.File) {
	imports := map[string]string{}
	for _, i := range file.Imports {
		path, _ := strconv.Unquote(i.Path.Value)
		if rest, ours := strings.CutPrefix(path, serverPackages+"/"); ours {
			name := filepath.Base(rest)
			if i.Name != nil {
				name = i.Name.Name
			}
			imports[name] = "../" + rest
		}
	}
	if s.functions[folder] == nil {
		s.functions[folder], s.constants[folder] = map[string][]function{}, map[string]ast.Expr{}
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			f := function{folder: folder, imports: imports, decl: d}
			s.functions[folder][d.Name.Name] = append(s.functions[folder][d.Name.Name], f)
			s.findRoutes(f)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if v, ok := spec.(*ast.ValueSpec); ok && d.Tok == token.CONST {
					for i, name := range v.Names {
						if i < len(v.Values) {
							s.constants[folder][name.Name] = v.Values[i]
						}
					}
				}
			}
		}
	}
}

func (s *source) findRoutes(f function) {
	ast.Inspect(f.decl, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		if pattern, ok := text(call.Args[0]); ok && strings.HasPrefix(pattern, "GET "+apiPrefix) {
			path := strings.TrimPrefix(pattern, "GET ")
			s.routes[path] = append(s.routes[path], handler{at: f, of: call.Args[1]})
		}
		return true
	})
}

func text(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	v, err := strconv.Unquote(lit.Value)
	return v, err == nil
}

func (s *source) number(folder string, e ast.Expr) (int, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		v, exact := constant.Int64Val(constant.MakeFromLiteral(e.Value, e.Kind, 0))
		return int(v), exact
	case *ast.UnaryExpr:
		v, ok := s.number(folder, e.X)
		return -v, ok && e.Op == token.SUB
	case *ast.Ident:
		of, ok := s.constants[folder][e.Name]
		if !ok {
			return 0, false
		}
		return s.number(folder, of)
	case *ast.BinaryExpr:
		a, one := s.number(folder, e.X)
		b, two := s.number(folder, e.Y)
		if !one || !two {
			return 0, false
		}
		if e.Op == token.SHL {
			return a << b, true
		}
		v, exact := constant.Int64Val(constant.BinaryOp(constant.MakeInt64(int64(a)), e.Op, constant.MakeInt64(int64(b))))
		return int(v), exact
	}
	return 0, false
}

type reader struct {
	s      *source
	f      function
	values map[string]bool
	asked  map[string]bool
	lists  map[string][]string
	names  map[string]bool
	limits map[string]int
}

func (s *source) read(f function) (names map[string]bool, limits map[string]int) {
	if known, ok := s.names[f.decl]; ok {
		return known, s.limits[f.decl]
	}
	r := reader{s: s, f: f, values: map[string]bool{}, asked: map[string]bool{}, lists: map[string][]string{}, names: map[string]bool{}, limits: map[string]int{}}
	s.names[f.decl], s.limits[f.decl] = r.names, r.limits
	if f.decl.Body == nil {
		return r.names, r.limits
	}
	r.know(f.decl.Type)
	ast.Inspect(f.decl.Body, r.learn)
	ast.Inspect(f.decl.Body, r.look)
	return r.names, r.limits
}

func (r *reader) know(t *ast.FuncType) {
	for _, field := range t.Params.List {
		of := kindOf(field.Type)
		for _, name := range field.Names {
			r.values[name.Name] = r.values[name.Name] || of == "Values"
			r.asked[name.Name] = r.asked[name.Name] || of == "Request"
		}
	}
}

func kindOf(e ast.Expr) string {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return ""
}

func (r *reader) learn(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncLit:
		r.know(n.Type)
	case *ast.AssignStmt:
		for i, right := range n.Rhs {
			if name, ok := n.Lhs[min(i, len(n.Lhs)-1)].(*ast.Ident); ok {
				r.values[name.Name] = r.values[name.Name] || r.isValues(right)
				r.asked[name.Name] = r.asked[name.Name] || r.isRequest(right)
			}
		}
	case *ast.RangeStmt:
		list, ok := n.X.(*ast.CompositeLit)
		name, named := n.Value.(*ast.Ident)
		if !ok || !named {
			return true
		}
		for _, e := range list.Elts {
			if v, ok := text(e); ok {
				r.lists[name.Name] = append(r.lists[name.Name], v)
			}
		}
	}
	return true
}

func (r *reader) isValues(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ident:
		return r.values[e.Name]
	case *ast.CallExpr:
		sel, ok := e.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Query" || len(e.Args) != 0 {
			return false
		}
		of, ok := sel.X.(*ast.SelectorExpr)
		return ok && of.Sel.Name == "URL" && r.isRequest(of.X)
	}
	return false
}

func (r *reader) isRequest(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ident:
		return r.asked[e.Name]
	case *ast.CallExpr:
		sel, ok := e.Fun.(*ast.SelectorExpr)
		return ok && (sel.Sel.Name == "WithContext" || sel.Sel.Name == "Clone") && r.isRequest(sel.X)
	}
	return false
}

func (r *reader) look(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.IndexExpr:
		if r.isValues(n.X) {
			r.add(n.Index)
		}
	case *ast.CallExpr:
		r.call(n)
	}
	return true
}

func (r *reader) call(c *ast.CallExpr) {
	sel, isSel := c.Fun.(*ast.SelectorExpr)
	if isSel && (sel.Sel.Name == "Get" || sel.Sel.Name == "Has") && len(c.Args) == 1 && r.isValues(sel.X) {
		r.add(c.Args[0])
		return
	}
	if id, ok := c.Fun.(*ast.Ident); isSel && sel.Sel.Name == "IntParam" || ok && id.Name == "intParam" {
		r.add(c.Args[1])
		name, _ := text(c.Args[1])
		if most, ok := r.s.number(r.f.folder, c.Args[len(c.Args)-1]); ok {
			r.limits[name] = max(r.limits[name], most)
		}
		return
	}
	if !slices.ContainsFunc(c.Args, func(e ast.Expr) bool { return r.isRequest(e) || r.isValues(e) }) {
		return
	}
	for _, f := range r.s.called(r.f, c.Fun) {
		names, limits := r.s.read(f)
		maps.Copy(r.names, names)
		for name, most := range limits {
			r.limits[name] = max(r.limits[name], most)
		}
		for name := range names {
			if i := paramAt(f.decl.Type, name); strings.HasPrefix(name, unresolved) && i >= 0 && i < len(c.Args) {
				delete(r.names, name)
				r.add(c.Args[i])
			}
		}
	}
}

const unresolved = "?"

func (r *reader) add(e ast.Expr) {
	if v, ok := text(e); ok {
		r.names[v] = true
		return
	}
	name, ok := e.(*ast.Ident)
	if !ok {
		r.names[unresolved] = true
		return
	}
	if of, ok := r.s.constants[r.f.folder][name.Name]; ok {
		r.add(of)
		return
	}
	if list, ok := r.lists[name.Name]; ok {
		for _, v := range list {
			r.names[v] = true
		}
		return
	}
	if closure, i := r.closureWith(name.Name); closure != "" {
		r.addCalls(closure, i)
		return
	}
	r.names[unresolved+name.Name] = true
}

func (r *reader) closureWith(param string) (name string, at int) {
	at = -1
	ast.Inspect(r.f.decl.Body, func(n ast.Node) bool {
		set, ok := n.(*ast.AssignStmt)
		if !ok || len(set.Rhs) != 1 {
			return true
		}
		lit, ok := set.Rhs[0].(*ast.FuncLit)
		if !ok {
			return true
		}
		if i := paramAt(lit.Type, unresolved+param); i >= 0 {
			if id, ok := set.Lhs[0].(*ast.Ident); ok {
				name, at = id.Name, i
			}
		}
		return true
	})
	return name, at
}

func (r *reader) addCalls(closure string, at int) {
	ast.Inspect(r.f.decl.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && at < len(c.Args) {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == closure {
				r.add(c.Args[at])
			}
		}
		return true
	})
}

func paramAt(t *ast.FuncType, name string) int {
	i := 0
	for _, field := range t.Params.List {
		for _, p := range field.Names {
			if unresolved+p.Name == name {
				return i
			}
			i++
		}
	}
	return -1
}

func (s *source) called(from function, e ast.Expr) []function {
	switch e := e.(type) {
	case *ast.Ident:
		return s.functions[from.folder][e.Name]
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok {
			if folder, ok := from.imports[x.Name]; ok {
				return s.functions[folder][e.Sel.Name]
			}
		}
		if here := s.functions[from.folder][e.Sel.Name]; len(here) > 0 {
			return here
		}
		var out []function
		for _, folder := range slices.Sorted(maps.Values(from.imports)) {
			out = append(out, s.functions[folder][e.Sel.Name]...)
		}
		return out
	}
	return nil
}

func (s *source) readBy(h handler) (names map[string]bool, limits map[string]int) {
	names, limits = map[string]bool{}, map[string]int{}
	ast.Inspect(h.of, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		for _, f := range s.called(h.at, e) {
			more, most := s.read(f)
			maps.Copy(names, more)
			maps.Copy(limits, most)
		}
		return true
	})
	return names, limits
}
