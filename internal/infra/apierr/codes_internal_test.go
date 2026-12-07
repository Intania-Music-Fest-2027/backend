package apierr

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"testing"
)

func TestCodeByStatus_AgreesWithRegistry(t *testing.T) {
	t.Parallel()
	for status, code := range codeByStatus {
		info, ok := registry[code]
		if !ok {
			t.Errorf("codeByStatus[%d] = %s, which is not in the registry", status, code)
			continue
		}
		if info.Status != status {
			t.Errorf("codeByStatus[%d] = %s, but its registry status is %d", status, code, info.Status)
		}
	}
}

func TestRegistry_MatchesEveryCodeConstant(t *testing.T) {
	t.Parallel()
	file, err := parser.ParseFile(token.NewFileSet(), "codes.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var declared []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if ident, ok := vs.Type.(*ast.Ident); !ok || ident.Name != "Code" {
				continue
			}
			for i, v := range vs.Values {
				name := "?"
				if i < len(vs.Names) {
					name = vs.Names[i].Name
				}
				lit, ok := v.(*ast.BasicLit)
				if !ok {
					t.Errorf("constant %s is not a string literal", name)
					continue
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Errorf("constant %s: %v", name, err)
					continue
				}
				declared = append(declared, s)
			}
		}
	}
	registered := make([]string, 0, len(registry))
	for c := range registry {
		registered = append(registered, string(c))
	}
	slices.Sort(declared)
	slices.Sort(registered)
	if !slices.Equal(declared, registered) {
		t.Errorf("Code constants %v do not match registry keys %v", declared, registered)
	}
}
