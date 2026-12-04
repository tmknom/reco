package changeplan

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// declaredConstantCount は、file が typeName を書いた最初の定数から iota + 1 で続けて宣言した定数の数を返す。
// 定数を足して全値の一覧に足し忘れたことを、写した期待値では検出できないため、期待値を宣言から読む。
func declaredConstantCount(t *testing.T, file, typeName string) int {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", file, err)
	}
	count := 0
	for _, decl := range parsed.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		first := gen.Specs[0].(*ast.ValueSpec)
		if ident, ok := first.Type.(*ast.Ident); !ok || ident.Name != typeName {
			continue
		}
		count += len(gen.Specs)
	}
	return count
}
