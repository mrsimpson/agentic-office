package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestContractTestsRunInParallel checks that every Test function of tests/contract calls
// t.Parallel() as its first statement, so that the suite stays fast. A test that cannot run in
// parallel says why in a comment right above the function: "// not parallel: <reason>".
func TestContractTestsRunInParallel(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "tests", "contract")
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files in %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	tests := 0
	for _, file := range files {
		f, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Body == nil {
				continue
			}
			tests++
			if reason, ok := notParallel(fn); ok {
				if reason == "" {
					t.Errorf("%s: %s has \"// not parallel:\" without a reason", filepath.Base(file), fn.Name.Name)
				}
				continue
			}
			if !startsWithParallel(fn) {
				t.Errorf("%s: %s must call t.Parallel() as its first statement (or say \"// not parallel: <reason>\" above it)",
					filepath.Base(file), fn.Name.Name)
			}
		}
	}
	if tests == 0 {
		t.Fatal("found no test functions in tests/contract")
	}
}

// notParallel returns the reason of a comment "// not parallel: <reason>" in the doc comment of fn.
func notParallel(fn *ast.FuncDecl) (string, bool) {
	if fn.Doc == nil {
		return "", false
	}
	for _, c := range fn.Doc.List {
		text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if rest, ok := strings.CutPrefix(text, "not parallel:"); ok {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}

// startsWithParallel reports whether the first statement of fn is a call of Parallel on its
// testing parameter.
func startsWithParallel(fn *ast.FuncDecl) bool {
	if len(fn.Body.List) == 0 {
		return false
	}
	stmt, ok := fn.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := stmt.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Parallel" {
		return false
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) != 1 {
		return false
	}
	return recv.Name == params[0].Names[0].Name
}
