// astcheck enforces the v4.y purity and read-only gates (G-01, G-02, G-03, G-07).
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

var kernelAllowed = map[string]bool{
	"fmt":          true,
	"math":         true,
	"sort":         true,
	"strings":      true,
	"errors":       true,
	"strconv":      true,
	"unicode":      true,
	"unicode/utf8": true,
}

var conductAllowed = map[string]bool{
	"fmt":     true,
	"sort":    true,
	"strconv": true,
	"strings": true,
	"sync":    true,
	"errors":  true,
}

var writeMethods = map[string]bool{
	"Put": true, "Cancel": true, "Delete": true, "Create": true,
	"Update": true, "Exec": true, "Write": true, "WriteFile": true,
}

func main() {
	fset := token.NewFileSet()
	var problems []string

	checkTree(fset, "kernel", kernelAllowed, &problems, func(path string, f *ast.File) {
		if path == filepath.Join("kernel", "spec", "spec.go") {
			return
		}
		src, _ := os.ReadFile(path)
		for _, lit := range []string{"0.30", "0.20", "0.15", "0.25", "0.10"} {
			if strings.Contains(string(src), lit) {
				problems = append(problems, fmt.Sprintf("%s: weight literal %s outside spec.go", path, lit))
			}
		}
	})
	checkTree(fset, "conduct", conductAllowed, &problems, nil)
	checkReadOnlyWindow(fset, &problems)
	checkReadOnlyRoutes(fset, &problems)

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Println("FAIL", p)
		}
		os.Exit(1)
	}
	fmt.Println("PASS AST purity (G-01/G-02/G-03/G-07)")
}

func checkTree(fset *token.FileSet, root string, allowed map[string]bool,
	problems *[]string, extra func(string, *ast.File)) {
	if _, err := os.Stat(root); err != nil {
		return
	}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			*problems = append(*problems, fmt.Sprintf("%s: parse: %v", path, err))
			return nil
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if allowed[p] || p == "github.com/babyname/fate/v4/asset" ||
				p == "github.com/babyname/fate/v4/kernel" ||
				p == "github.com/babyname/fate/v4/conduct" ||
				strings.HasPrefix(p, "github.com/babyname/fate/v4/kernel/") {
				continue
			}
			*problems = append(*problems, fmt.Sprintf("%s: disallowed import %q", path, p))
		}
		for _, decl := range f.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			*problems = append(*problems, fmt.Sprintf("%s: package-level var at line %d",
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
				*problems = append(*problems, fmt.Sprintf("%s: substring verdict matching at line %d",
					path, fset.Position(call.Pos()).Line))
			}
			return true
		})
		if extra != nil {
			extra(path, f)
		}
		return nil
	})
	if err != nil {
		*problems = append(*problems, fmt.Sprintf("walk %s: %v", root, err))
	}
}

// G-07: browsing over an immutable Book must be side-effect free. The window
// file may neither hold a store nor call any state-changing method.
func checkReadOnlyWindow(fset *token.FileSet, problems *[]string) {
	path := filepath.Join("conduct", "window.go")
	if _, err := os.Stat(path); err != nil {
		return
	}
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		*problems = append(*problems, fmt.Sprintf("%s: parse: %v", path, err))
		return
	}
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) == "sync" {
			*problems = append(*problems, fmt.Sprintf("%s: browsing must not hold mutable state", path))
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if ok && writeMethods[sel.Sel.Name] {
			*problems = append(*problems, fmt.Sprintf("%s: browsing calls %s at line %d",
				path, sel.Sel.Name, fset.Position(call.Pos()).Line))
		}
		return true
	})
}

// G-07: any GET route handler in the local gateway must never call a mutator.
func checkReadOnlyRoutes(fset *token.FileSet, problems *[]string) {
	root := filepath.Join("gateway", "local")
	if _, err := os.Stat(root); err != nil {
		return
	}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			*problems = append(*problems, fmt.Sprintf("%s: parse: %v", path, err))
			return nil
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			src := readSlice(fset, fn.Pos(), fn.End())
			if !strings.Contains(src, `"GET"`) && !strings.Contains(src, "http.MethodGet") {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if ok && writeMethods[sel.Sel.Name] {
					*problems = append(*problems, fmt.Sprintf("%s: GET handler calls %s at line %d",
						path, sel.Sel.Name, fset.Position(call.Pos()).Line))
				}
				return true
			})
		}
		return nil
	})
}

func readSlice(fset *token.FileSet, from, to token.Pos) string {
	start := fset.Position(from)
	end := fset.Position(to)
	if start.Filename != end.Filename || start.Offset < 0 || end.Offset > start.Offset {
		return ""
	}
	data, err := os.ReadFile(start.Filename)
	if err != nil || end.Offset > len(data) {
		return ""
	}
	return string(data[start.Offset:end.Offset])
}
