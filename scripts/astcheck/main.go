// astcheck enforces the v4.y kernel purity gates (G-01, G-02, G-03).
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

var allowedImports = map[string]bool{
	"fmt":          true,
	"math":         true,
	"sort":         true,
	"strings":      true,
	"errors":       true,
	"strconv":      true,
	"unicode":      true,
	"unicode/utf8": true,
}

func main() {
	fset := token.NewFileSet()
	var problems []string
	err := filepath.Walk("kernel", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: parse: %v", path, err))
			return nil
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if allowedImports[p] || p == "github.com/babyname/fate/v4/asset" ||
				strings.HasPrefix(p, "github.com/babyname/fate/v4/kernel/") {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s: disallowed import %q", path, p))
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s: package-level var at line %d",
				path, fset.Position(gd.Pos()).Line))
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Contains" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "strings" {
				problems = append(problems, fmt.Sprintf("%s: substring verdict matching at line %d",
					path, fset.Position(call.Pos()).Line))
			}
			return true
		})
		if path != filepath.Join("kernel", "spec", "spec.go") {
			src, _ := os.ReadFile(path)
			for _, lit := range []string{"0.30", "0.20", "0.15", "0.25", "0.10"} {
				if strings.Contains(string(src), lit) {
					problems = append(problems, fmt.Sprintf("%s: weight literal %s outside spec.go", path, lit))
				}
			}
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Println("FAIL", p)
		}
		os.Exit(1)
	}
	fmt.Println("PASS kernel AST purity (G-01/G-02/G-03)")
}
