package setting

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestRepositorySettingUnits_FollowsConfigurationOrder(t *testing.T) {
	want := []Key{DeleteBranchOnMerge, AllowAutoMerge, AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge, AllowUpdateBranch, SquashMergeCommit, MergeCommit, HasIssues, HasProjects, HasWiki, WebCommitSignoffRequired, Description, Homepage, Topics, IsTemplate, HasPullRequests, PullRequestCreation, DefaultBranch, ActionsEnabled, AllowedActions, SelectedActions, SHAPinningRequired, DefaultWorkflowPermissions, CanApprovePullRequestReviews, ActionsAccessLevel, ForkPullRequestApproval, PrivateForkPullRequestWorkflows, RetentionDays, OIDCSubject, DependabotAlerts, DependabotSecurityUpdates, SecretScanningEnabled, RepositoryPushProtection, PrivateVulnerabilityReportingEnabled, DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel}
	if got := RepositorySettingUnits(); !slices.Equal(got, want) {
		t.Errorf("RepositorySettingUnits() = %v, want %v", got, want)
	}
}

// Environment の中の設定を足して一覧に足し忘れたことを検出するため、期待値を写さず、Environment の領域のキーから導く。
func TestEnvironmentSettingUnits_AreTheSettingsInEnvironments(t *testing.T) {
	var want []Key
	for _, key := range Keys() {
		if key.Area() == AreaEnvironments && key != EnvironmentResource {
			want = append(want, key)
		}
	}
	if got := EnvironmentSettingUnits(); !slices.Equal(got, want) {
		t.Errorf("EnvironmentSettingUnits() = %v, want %v", got, want)
	}
}

// TestKeys は、Keys が key.go で型 Key として宣言したすべての定数を宣言の並びで返すことを確かめる。
// 定数の一覧を宣言から読むのは、定数を足して Keys に足し忘れたことを、写した期待値では検出できないため。
func TestKeys(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "key.go", nil, 0)
	if err != nil {
		t.Fatalf("parse key.go: %v", err)
	}
	var want []Key
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec := spec.(*ast.ValueSpec)
			if ident, ok := valueSpec.Type.(*ast.Ident); !ok || ident.Name != "Key" {
				continue
			}
			for _, value := range valueSpec.Values {
				unquoted, err := strconv.Unquote(value.(*ast.BasicLit).Value)
				if err != nil {
					t.Fatalf("unquote %v: %v", value, err)
				}
				want = append(want, Key(unquoted))
			}
		}
	}
	if got := Keys(); !slices.Equal(got, want) {
		t.Errorf("Keys() = %v, want %v", got, want)
	}
}

// TestDefaultSetupSettingsUnderState は、Default setup の状態の下位の設定が、状態を含まない3設定であることを確かめる。
func TestDefaultSetupSettingsUnderState(t *testing.T) {
	want := []Key{DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel}
	if got := DefaultSetupSettingsUnderState(); !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
		t.Errorf("DefaultSetupSettingsUnderState() = %v, want %v in any order", got, want)
	}
}

// TestKey_IsUnderDefaultSetupState は、状態の下位の設定が状態そのものを含まないことを確かめる。
func TestKey_IsUnderDefaultSetupState(t *testing.T) {
	cases := []struct {
		key  Key
		want bool
	}{
		{key: DefaultSetupLanguages, want: true},
		{key: DefaultSetupState, want: false},
	}
	for _, tc := range cases {
		t.Run(string(tc.key), func(t *testing.T) {
			if got := tc.key.IsUnderDefaultSetupState(); got != tc.want {
				t.Errorf("IsUnderDefaultSetupState() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestConfiguresDefaultSetup は、構成済みにする宣言が、状態を configured とする宣言に限られることを確かめる。
func TestConfiguresDefaultSetup(t *testing.T) {
	cases := []struct {
		name    string
		key     Key
		desired Value
		want    bool
	}{
		{name: "state configured configures", key: DefaultSetupState, desired: CodeScanningDefaultSetupStateValue(CodeScanningDefaultSetupConfigured), want: true},
		{name: "state not-configured does not configure", key: DefaultSetupState, desired: CodeScanningDefaultSetupStateValue(CodeScanningDefaultSetupNotConfigured), want: false},
		{name: "a setting under the state does not configure", key: DefaultSetupQuerySuite, desired: CodeScanningQuerySuiteValue(CodeScanningQuerySuiteExtended), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ConfiguresDefaultSetup(tc.key, tc.desired); got != tc.want {
				t.Errorf("ConfiguresDefaultSetup() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestMergeMethods は、マージ方式の列挙が YAML 設定仕様の表の並びで、allow_update_branch を含まないことを確かめる。
// 並びは適用不能の理由に示すマージ方式の並びになる。
func TestMergeMethods(t *testing.T) {
	want := []Key{AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge}
	if got := MergeMethods(); !slices.Equal(got, want) {
		t.Errorf("MergeMethods() = %v, want %v", got, want)
	}
}

// TestKey_CorrespondingMergeMethod は、マージメッセージだけが対応するマージ方式を持ち、squash merge と merge commit を取り違えないことを確かめる。
func TestKey_CorrespondingMergeMethod(t *testing.T) {
	tests := []struct {
		key        Key
		wantMethod Key
		wantOK     bool
	}{
		{key: SquashMergeCommit, wantMethod: AllowSquashMerge, wantOK: true},
		{key: MergeCommit, wantMethod: AllowMergeCommit, wantOK: true},
		{key: AllowSquashMerge},
	}
	for _, tt := range tests {
		t.Run(string(tt.key), func(t *testing.T) {
			method, ok := tt.key.CorrespondingMergeMethod()
			if method != tt.wantMethod || ok != tt.wantOK {
				t.Errorf("CorrespondingMergeMethod() = (%q, %t), want (%q, %t)", method, ok, tt.wantMethod, tt.wantOK)
			}
		})
	}
}

func TestKeyArea(t *testing.T) {
	tests := []struct {
		key  Key
		want Area
	}{
		{key: DeleteBranchOnMerge, want: AreaGeneral},
		{key: AllowAutoMerge, want: AreaGeneral},
		{key: AllowSquashMerge, want: AreaGeneral},
		{key: AllowMergeCommit, want: AreaGeneral},
		{key: AllowRebaseMerge, want: AreaGeneral},
		{key: AllowUpdateBranch, want: AreaGeneral},
		{key: SquashMergeCommit, want: AreaGeneral},
		{key: MergeCommit, want: AreaGeneral},
		{key: HasIssues, want: AreaGeneral},
		{key: HasProjects, want: AreaGeneral},
		{key: HasWiki, want: AreaGeneral},
		{key: WebCommitSignoffRequired, want: AreaGeneral},
		{key: Description, want: AreaGeneral},
		{key: Homepage, want: AreaGeneral},
		{key: Topics, want: AreaGeneral},
		{key: IsTemplate, want: AreaGeneral},
		{key: HasPullRequests, want: AreaGeneral},
		{key: PullRequestCreation, want: AreaGeneral},
		{key: DefaultBranch, want: AreaGeneral},
		{key: ActionsEnabled, want: AreaActionsPermissions},
		{key: AllowedActions, want: AreaActionsPermissions},
		{key: SHAPinningRequired, want: AreaActionsPermissions},
		{key: SelectedActions, want: AreaActionsPermissions},
		{key: DefaultWorkflowPermissions, want: AreaWorkflowPermissions},
		{key: CanApprovePullRequestReviews, want: AreaWorkflowPermissions},
		{key: ActionsAccessLevel, want: AreaActionsAccess},
		{key: ForkPullRequestApproval, want: AreaForkPullRequestApproval},
		{key: PrivateForkPullRequestWorkflows, want: AreaPrivateForkPullRequestWorkflows},
		{key: RetentionDays, want: AreaRetention},
		{key: OIDCSubject, want: AreaOIDCSubject},
		{key: RepositoryVariable, want: AreaRepositoryVariables},
		{key: EnvironmentResource, want: AreaEnvironments},
		{key: EnvironmentDeploymentBranchPolicy, want: AreaEnvironments},
		{key: EnvironmentReviewerSet, want: AreaEnvironments},
		{key: EnvironmentPreventSelfReview, want: AreaEnvironments},
		{key: EnvironmentWaitTimer, want: AreaEnvironments},
		{key: EnvironmentAdminBypass, want: AreaEnvironments},
		{key: EnvironmentVariable, want: AreaEnvironmentVariables},
		{key: DependabotAlerts, want: AreaDependabot},
		{key: DependabotSecurityUpdates, want: AreaDependabot},
		{key: SecretScanningEnabled, want: AreaSecretScanning},
		{key: RepositoryPushProtection, want: AreaSecretScanning},
		{key: PrivateVulnerabilityReportingEnabled, want: AreaPrivateVulnerabilityReporting},
		{key: DefaultSetupState, want: AreaCodeScanningDefaultSetup},
		{key: DefaultSetupLanguages, want: AreaCodeScanningDefaultSetup},
		{key: DefaultSetupQuerySuite, want: AreaCodeScanningDefaultSetup},
		{key: DefaultSetupThreatModel, want: AreaCodeScanningDefaultSetup},
		{key: RulesetResource, want: AreaRulesets},
	}
	for _, tt := range tests {
		t.Run(string(tt.key), func(t *testing.T) {
			if got := tt.key.Area(); got != tt.want {
				t.Errorf("Area() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKey_HasEnvironmentName(t *testing.T) {
	tests := []struct {
		key  Key
		want bool
	}{
		{key: EnvironmentResource, want: true},
		{key: EnvironmentDeploymentBranchPolicy, want: true},
		{key: EnvironmentReviewerSet, want: true},
		{key: EnvironmentVariable, want: true},
		{key: RepositoryVariable, want: false},
		{key: AllowAutoMerge, want: false},
		{key: RulesetResource, want: false},
	}
	for _, tt := range tests {
		t.Run(string(tt.key), func(t *testing.T) {
			if got := tt.key.HasEnvironmentName(); got != tt.want {
				t.Errorf("HasEnvironmentName() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKey_HasVariableName(t *testing.T) {
	tests := []struct {
		key  Key
		want bool
	}{
		{key: RepositoryVariable, want: true},
		{key: EnvironmentVariable, want: true},
		{key: EnvironmentResource, want: false},
		{key: RulesetResource, want: false},
		{key: AllowAutoMerge, want: false},
	}
	for _, tt := range tests {
		t.Run(string(tt.key), func(t *testing.T) {
			if got := tt.key.HasVariableName(); got != tt.want {
				t.Errorf("HasVariableName() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKey_HasRulesetName(t *testing.T) {
	tests := []struct {
		key  Key
		want bool
	}{
		{key: RulesetResource, want: true},
		{key: RepositoryVariable, want: false},
		{key: EnvironmentResource, want: false},
		{key: AllowAutoMerge, want: false},
	}
	for _, tt := range tests {
		t.Run(string(tt.key), func(t *testing.T) {
			if got := tt.key.HasRulesetName(); got != tt.want {
				t.Errorf("HasRulesetName() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKeyArea_UnknownKeyPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Area() did not panic for an unknown key")
		}
	}()
	Key("general.unknown").Area()
}

// TestMappingKeys_EncloseTheirKeys は、すべての Key の値のパスが、まとまりのキーの名前を正しい位置に並べ、管理の単位を宣言するキーで終わることを確かめる。
// まとまりのキーの名前と Key の値は、どちらも設定宣言のキーの名前を書くため、片方だけを直すか、まとまりのキーの定数を足し忘れたら失敗させる。
// 期待するパスを設定の領域ごとに定数から組み立てるため、設定の領域を足すと、lint の exhaustive がこの switch の足し忘れを報告する。
func TestMappingKeys_EncloseTheirKeys(t *testing.T) {
	environments := EnvironmentResource.DeclaredKeyName()
	enclosing := func(key Key) []string {
		switch key.Area() {
		case AreaGeneral:
			return []string{GeneralMappingKey}
		case AreaActionsPermissions:
			return []string{ActionsMappingKey, ActionsPermissionsMappingKey}
		case AreaWorkflowPermissions:
			return []string{ActionsMappingKey, WorkflowPermissionsMappingKey}
		case AreaActionsAccess:
			return []string{ActionsMappingKey, ActionsAccessMappingKey}
		case AreaForkPullRequestApproval:
			return []string{ActionsMappingKey, ForkPullRequestApprovalMappingKey}
		case AreaRetention:
			return []string{ActionsMappingKey, RetentionMappingKey}
		case AreaPrivateForkPullRequestWorkflows, AreaOIDCSubject, AreaRepositoryVariables:
			return []string{ActionsMappingKey}
		case AreaEnvironments:
			if key == EnvironmentResource {
				return nil
			}
			return []string{environments}
		case AreaEnvironmentVariables:
			return []string{environments}
		case AreaDependabot, AreaSecretScanning, AreaPrivateVulnerabilityReporting:
			return []string{SecurityMappingKey}
		case AreaCodeScanningDefaultSetup:
			return []string{SecurityMappingKey, DefaultSetupMappingKey}
		case AreaRulesets:
			return nil
		}
		t.Fatalf("no enclosing mapping keys for %s", key)
		return nil
	}
	for _, key := range Keys() {
		t.Run(string(key), func(t *testing.T) {
			want := strings.Join(append(enclosing(key), key.DeclaredKeyName()), ".")
			if string(key) != want {
				t.Errorf("key path = %q, want %q", key, want)
			}
		})
	}
}

// TestKey_DeclaredKeyName は、管理の単位を宣言するキーとして、キーのパスの最も内側の要素を返し、パスが一つの要素だけならそれを返すことを確かめる。
func TestKey_DeclaredKeyName(t *testing.T) {
	tests := []struct {
		key  Key
		want string
	}{
		{key: DependabotAlerts, want: "dependabot_alerts"},
		{key: RulesetResource, want: "rulesets"},
	}
	for _, tt := range tests {
		t.Run(string(tt.key), func(t *testing.T) {
			if got := tt.key.DeclaredKeyName(); got != tt.want {
				t.Errorf("DeclaredKeyName() = %q, want %q", got, tt.want)
			}
		})
	}
}
