package execution

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestLintRulesCoverEntryPointsAndAssembly は、lint の forbidigo 規則が列挙する名前が、この package の公開関数と過不足なく一致することを確かめる。
// 規則は関数を名前で見分けるため、記録か承認された変更計画を作る公開関数を足して規則に足し忘れると、ほかの package から呼んでも lint が検出しない。
// 記録を組み立てる関数は、戻り値が記録かその部品の型の関数で、承認の成立は、戻り値の先頭が承認された変更計画の関数である。
//
//trace:checks INV-003
func TestLintRulesCoverEntryPointsAndAssembly(t *testing.T) {
	rules := forbiddenExecutionFunctions(t)
	recordParts := []string{"RepositoryRecord", "ChangeRecord", "OperationRecord", "PreconditionCheck", "DesiredStateConfirmation", "OperationFailure", "UnexpectedOutsideChange", "OutsideObservation"}
	assembly, approval := exportedFunctionsReturning(t, recordParts), exportedFunctionsReturning(t, []string{"ApprovedChangePlan"})

	if got := rules["only internal/execution and tests assemble execution records"]; !slices.Equal(got, assembly) {
		t.Errorf("forbidigo assembly rule names %v, want the exported functions returning a record or its part %v", got, assembly)
	}
	if got := rules["only internal/apply obtains the approval and executes the approved changes"]; !slices.Equal(got, append(slices.Clone(approval), "Execute")) {
		t.Errorf("forbidigo approval rule names %v, want %v and Execute", got, approval)
	}
}

// forbiddenExecutionFunctions は、lint の設定の forbidigo 規則のうち execution の関数を名指すものを、msg ごとに名前の並び (昇順) で返す。
func forbiddenExecutionFunctions(t *testing.T) map[string][]string {
	t.Helper()
	config, err := os.ReadFile("../../scripts/golangci-lint/.golangci.yml")
	if err != nil {
		t.Fatalf("read lint configuration: %v", err)
	}
	rules := map[string][]string{}
	for _, m := range regexp.MustCompile(`pattern: \^execution\\\.\(([A-Za-z|]+)\)\$\s+msg: (.+)`).FindAllSubmatch(config, -1) {
		names := strings.Split(string(m[1]), "|")
		slices.Sort(names)
		rules[strings.TrimSpace(string(m[2]))] = names
	}
	if len(rules) == 0 {
		t.Fatal("lint configuration has no forbidigo pattern naming execution functions")
	}
	return rules
}

// exportedFunctionsReturning は、この package のテスト以外のファイルの、レシーバのない公開関数のうち、戻り値の先頭が types のどれかの型のものの名前を昇順で返す。
func exportedFunctionsReturning(t *testing.T, types []string) []string {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, decl := range file.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if !ok || f.Recv != nil || !f.Name.IsExported() || f.Type.Results == nil {
				continue
			}
			if result, ok := f.Type.Results.List[0].Type.(*ast.Ident); ok && slices.Contains(types, result.Name) {
				names = append(names, f.Name.Name)
			}
		}
	}
	slices.Sort(names)
	return names
}
