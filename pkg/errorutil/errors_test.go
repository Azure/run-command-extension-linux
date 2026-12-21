package errorutil

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	pkgerrors "github.com/pkg/errors"
)

type legacyWrapper struct{ err error }

func (e legacyWrapper) Error() string { return e.err.Error() }
func (e legacyWrapper) Cause() error  { return e.err }

func TestClarificationWrapping(t *testing.T) {
	cause := errors.New("original message")
	classified := Ensure(123, cause)
	for _, err := range []error{
		classified,
		clarificationError{code: 123, err: cause},
		fmt.Errorf("context: %w", classified),
		pkgerrors.Wrap(classified, "context"),
		legacyWrapper{classified},
		errors.Join(cause, classified),
	} {
		code, ok := Find(err)
		if !ok || code != 123 {
			t.Fatalf("Find(%T) = %d, %v", err, code, ok)
		}
		if Ensure(-456, err) != err {
			t.Fatal("replaced an existing clarification")
		}
	}
	if classified.Error() != cause.Error() || !errors.Is(classified, cause) {
		t.Fatal("changed the original error")
	}
	var typedNil *clarificationError
	for _, err := range []error{nil, cause, typedNil} {
		if _, ok := Find(err); ok {
			t.Fatalf("unexpected clarification for %T", err)
		}
	}
	if Ensure(123, nil) != nil {
		t.Fatal("nil error became a failure")
	}
}

func TestCodesHaveExactlyOneAssignmentSite(t *testing.T) {
	fset := token.NewFileSet()
	codes, err := parser.ParseFile(fset, "codes.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	sites := map[string]int{}
	values := map[int]string{}
	ast.Inspect(codes, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok {
			text := spec.Values[0]
			sign := 1
			if unary, ok := text.(*ast.UnaryExpr); ok {
				sign, text = -1, unary.X
			}
			value, err := strconv.Atoi(text.(*ast.BasicLit).Value)
			if err != nil {
				t.Fatal(err)
			}
			value *= sign
			name := spec.Names[0].Name
			if previous, ok := values[value]; ok || value == 0 {
				t.Fatalf("code %d reused by %s and %s", value, previous, name)
			}
			values[value], sites[name] = name, 0
		}
		return true
	})
	err = filepath.Walk(filepath.Join("..", ".."), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == "vendor" || info.Name() == ".git" || info.Name() == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || fn.Sel.Name != "Ensure" {
				return true
			}
			code, ok := call.Args[0].(*ast.SelectorExpr)
			if !ok {
				t.Errorf("%s: clarification must use a named code", fset.Position(call.Pos()))
				return true
			}
			if _, ok := sites[code.Sel.Name]; !ok {
				t.Errorf("unknown clarification %s", code.Sel.Name)
			}
			sites[code.Sel.Name]++
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, count := range sites {
		if count != 1 {
			t.Errorf("%s has %d assignment sites, want 1", name, count)
		}
	}
}
