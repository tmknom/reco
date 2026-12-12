package setting

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestParseEnumeration は、列挙の解析の規則を確かめる。
//
//trace:checks FR-004
func TestParseEnumeration(t *testing.T) {
	values := []RulesetTarget{RulesetTargetBranch, RulesetTargetTag}
	cases := []struct {
		name   string
		input  string
		want   RulesetTarget
		wantOK bool
	}{
		{name: "a value in the list is accepted", input: "tag", want: RulesetTargetTag, wantOK: true},
		{name: "a value not in the list is rejected", input: "push"},
		{name: "different case is rejected", input: "Branch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseEnumeration(tc.input, values)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("parseEnumeration(%q) = (%q, %t), want (%q, %t)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestParseFunctions_AcceptEveryValue は、各 ParseXxx が自分の型の一覧をつなぎ、一覧のすべての値を受理することを確かめる。
func TestParseFunctions_AcceptEveryValue(t *testing.T) {
	cases := []struct {
		name   string
		parse  func(string) (string, bool)
		values []string
	}{
		{name: "ParseAccessLevel", parse: parsedAsString(ParseAccessLevel), values: stringsOf(AccessLevels())},
		{name: "ParseAllowedActionsPolicy", parse: parsedAsString(ParseAllowedActionsPolicy), values: stringsOf(AllowedActionsPolicies())},
		{name: "ParsePermissionLevel", parse: parsedAsString(ParsePermissionLevel), values: stringsOf(PermissionLevels())},
		{name: "ParseForkPullRequestApprovalPolicy", parse: parsedAsString(ParseForkPullRequestApprovalPolicy), values: stringsOf(ForkPullRequestApprovalPolicies())},
		{name: "ParsePullRequestCreationPolicy", parse: parsedAsString(ParsePullRequestCreationPolicy), values: stringsOf(PullRequestCreationPolicies())},
		{name: "ParseSquashMergeCommitTitle", parse: parsedAsString(ParseSquashMergeCommitTitle), values: stringsOf(SquashMergeCommitTitles())},
		{name: "ParseSquashMergeCommitMessage", parse: parsedAsString(ParseSquashMergeCommitMessage), values: stringsOf(SquashMergeCommitMessages())},
		{name: "ParseMergeCommitTitle", parse: parsedAsString(ParseMergeCommitTitle), values: stringsOf(MergeCommitTitles())},
		{name: "ParseMergeCommitMessage", parse: parsedAsString(ParseMergeCommitMessage), values: stringsOf(MergeCommitMessages())},
		{name: "ParseCodeScanningDefaultSetupState", parse: parsedAsString(ParseCodeScanningDefaultSetupState), values: stringsOf(CodeScanningDefaultSetupStates())},
		{name: "ParseCodeScanningQuerySuite", parse: parsedAsString(ParseCodeScanningQuerySuite), values: stringsOf(CodeScanningQuerySuites())},
		{name: "ParseCodeScanningThreatModel", parse: parsedAsString(ParseCodeScanningThreatModel), values: stringsOf(CodeScanningThreatModels())},
		{name: "ParseDeploymentPatternType", parse: parsedAsString(ParseDeploymentPatternType), values: stringsOf(DeploymentPatternTypes())},
		{name: "ParseReviewerType", parse: parsedAsString(ParseReviewerType), values: stringsOf(ReviewerTypes())},
		{name: "ParseRulesetTarget", parse: parsedAsString(ParseRulesetTarget), values: stringsOf(RulesetTargets())},
		{name: "ParseRulesetEnforcement", parse: parsedAsString(ParseRulesetEnforcement), values: stringsOf(RulesetEnforcements())},
		{name: "ParseBypassActorType", parse: parsedAsString(ParseBypassActorType), values: stringsOf(BypassActorTypes())},
		{name: "ParseBypassMode", parse: parsedAsString(ParseBypassMode), values: stringsOf(BypassModes())},
		{name: "ParseRulesetRuleType", parse: parsedAsString(ParseRulesetRuleType), values: stringsOf(RulesetRuleTypes())},
		{name: "ParseAllowedMergeMethod", parse: parsedAsString(ParseAllowedMergeMethod), values: stringsOf(AllowedMergeMethods())},
		{name: "ParseAlertsThreshold", parse: parsedAsString(ParseAlertsThreshold), values: stringsOf(AlertsThresholds())},
		{name: "ParseSecurityAlertsThreshold", parse: parsedAsString(ParseSecurityAlertsThreshold), values: stringsOf(SecurityAlertsThresholds())},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, v := range tc.values {
				if got, ok := tc.parse(v); got != v || !ok {
					t.Errorf("%s(%q) = (%q, %t), want (%q, true)", tc.name, v, got, ok, v)
				}
			}
		})
	}
}

// TestEnumerations は、列挙の型ごとの一覧が、package で型を明示して宣言した文字列定数のすべてを宣言の並びで返すことを確かめる。
// 期待値を宣言から読むのは、定数を足して一覧に足し忘れたことを、写した期待値では検出できないため。
// 型名の集合も比べるため、文字列定数を持つ型を足して下の表に載せ忘れたときも失敗する。
func TestEnumerations(t *testing.T) {
	lists := map[string][]string{
		"Key":                           stringsOf(Keys()),
		"OptionalItem":                  stringsOf(oidcSubjectOptionalItems),
		"AccessLevel":                   stringsOf(AccessLevels()),
		"AllowedActionsPolicy":          stringsOf(AllowedActionsPolicies()),
		"PermissionLevel":               stringsOf(PermissionLevels()),
		"ForkPullRequestApprovalPolicy": stringsOf(ForkPullRequestApprovalPolicies()),
		"PullRequestCreationPolicy":     stringsOf(PullRequestCreationPolicies()),
		"SquashMergeCommitTitle":        stringsOf(SquashMergeCommitTitles()),
		"SquashMergeCommitMessage":      stringsOf(SquashMergeCommitMessages()),
		"MergeCommitTitle":              stringsOf(MergeCommitTitles()),
		"MergeCommitMessage":            stringsOf(MergeCommitMessages()),
		"CodeScanningDefaultSetupState": stringsOf(CodeScanningDefaultSetupStates()),
		"CodeScanningQuerySuite":        stringsOf(CodeScanningQuerySuites()),
		"CodeScanningThreatModel":       stringsOf(CodeScanningThreatModels()),
		"DeploymentBranchPolicyMode":    stringsOf(DeploymentBranchPolicyModes()),
		"DeploymentPatternType":         stringsOf(DeploymentPatternTypes()),
		"ReviewerType":                  stringsOf(ReviewerTypes()),
		"RulesetTarget":                 stringsOf(RulesetTargets()),
		"RulesetEnforcement":            stringsOf(RulesetEnforcements()),
		"BypassActorType":               stringsOf(BypassActorTypes()),
		"BypassMode":                    stringsOf(BypassModes()),
		"RulesetRuleType":               stringsOf(RulesetRuleTypes()),
		"AllowedMergeMethod":            stringsOf(AllowedMergeMethods()),
		"AlertsThreshold":               stringsOf(AlertsThresholds()),
		"SecurityAlertsThreshold":       stringsOf(SecurityAlertsThresholds()),
	}
	declared := declaredStringConstants(t)
	if got, want := slices.Sorted(maps.Keys(lists)), slices.Sorted(maps.Keys(declared)); !slices.Equal(got, want) {
		t.Fatalf("types with a list = %v, want the types with string constants %v", got, want)
	}
	for typeName, want := range declared {
		if got := lists[typeName]; !slices.Equal(got, want) {
			t.Errorf("list of %s = %v, want %v", typeName, got, want)
		}
	}
}

// declaredStringConstants は、package のテストでないソースで、型を明示して文字列リテラルで宣言した定数の値を、型名ごとに宣言の並びで返す。
// 文字列定数を持つ型に、リテラルでない値の定数 (ほかの定数からの式など) があれば失敗する。値を読めない定数を飛ばすと、一覧への足し忘れを見逃すため。
// iota で宣言した列挙は、文字列定数を持たないため対象にならない。
func declaredStringConstants(t *testing.T) map[string][]string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read the package directory: %v", err)
	}
	declared := map[string][]string{}
	var unreadable []string
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				valueSpec := spec.(*ast.ValueSpec)
				typeName, ok := valueSpec.Type.(*ast.Ident)
				if !ok {
					continue
				}
				for _, value := range valueSpec.Values {
					literal, ok := value.(*ast.BasicLit)
					if !ok || literal.Kind != token.STRING {
						unreadable = append(unreadable, typeName.Name)
						continue
					}
					unquoted, err := strconv.Unquote(literal.Value)
					if err != nil {
						t.Fatalf("unquote %s: %v", literal.Value, err)
					}
					declared[typeName.Name] = append(declared[typeName.Name], unquoted)
				}
			}
		}
	}
	for _, typeName := range unreadable {
		if _, ok := declared[typeName]; ok {
			t.Fatalf("a constant of %s is not a string literal; its value cannot be compared with the list", typeName)
		}
	}
	return declared
}

// parsedAsString は、列挙の解析 parse の結果を、型によらず文字列で比べられる形に変える。
func parsedAsString[T ~string](parse func(string) (T, bool)) func(string) (string, bool) {
	return func(s string) (string, bool) {
		v, ok := parse(s)
		return string(v), ok
	}
}

// stringsOf は、列挙の値を、宣言から読んだ文字列と比べられる形に変える。
func stringsOf[T ~string](values []T) []string {
	s := make([]string, len(values))
	for i, v := range values {
		s[i] = string(v)
	}
	return s
}
