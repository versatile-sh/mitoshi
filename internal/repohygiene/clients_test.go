package repohygiene

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var followsRedirects = map[string]string{
	"internal/github/client.go": "GitHub answers a renamed repository and the log of a job with a redirect",
}

func TestNoClientFollowsARedirectUnasked(t *testing.T) {
	follows, clients := map[string]bool{}, 0
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, decl := range file.Decls {
				n, bad := redirectsOf(decl, src)
				clients += n
				for _, at := range bad {
					follows[strings.TrimPrefix(filepath.ToSlash(path), "../../")] = true
					if name := strings.TrimPrefix(filepath.ToSlash(path), "../../"); followsRedirects[name] == "" {
						t.Errorf("%s: this client follows a redirect to any host; give it CheckRedirect: outbound.NoRedirect", fset.Position(at))
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if clients < 15 {
		t.Errorf("only %d clients were found", clients)
	}
	if got, want := slices.Sorted(maps.Keys(follows)), slices.Sorted(maps.Keys(followsRedirects)); !slices.Equal(got, want) {
		t.Errorf("clients that follow a redirect: %v, listed with a reason: %v", got, want)
	}
}

func redirectsOf(decl ast.Decl, src []byte) (clients int, bad []token.Pos) {
	stays := func(e ast.Expr) bool {
		text := string(src[e.Pos()-1 : e.End()-1])
		return strings.Contains(strings.ToLower(text), "noredirect") || strings.Contains(text, "ErrUseLastResponse")
	}
	later := false
	ast.Inspect(decl, func(n ast.Node) bool {
		if set, ok := n.(*ast.AssignStmt); ok && len(set.Lhs) == 1 && len(set.Rhs) == 1 {
			if sel, ok := set.Lhs[0].(*ast.SelectorExpr); ok && sel.Sel.Name == "CheckRedirect" && stays(set.Rhs[0]) {
				later = true
			}
		}
		return true
	})
	ast.Inspect(decl, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if !ofHTTP(n.Type, "Client") {
				return true
			}
			clients++
			ok := later
			for _, e := range n.Elts {
				if kv, is := e.(*ast.KeyValueExpr); is && ast.Unparen(kv.Key).(*ast.Ident).Name == "CheckRedirect" {
					ok = stays(kv.Value)
				}
			}
			if !ok {
				bad = append(bad, n.Pos())
			}
		case *ast.SelectorExpr:
			if ofHTTP(n, "DefaultClient", "Get", "Head", "Post", "PostForm") {
				bad = append(bad, n.Pos())
			}
		}
		return true
	})
	return clients, bad
}

func ofHTTP(e ast.Expr, names ...string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "http" && slices.Contains(names, sel.Sel.Name)
}
