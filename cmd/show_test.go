package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-003 FR-004 QR-001
func TestShow_Success(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "repository settings are shown", args: []string{"show", "--repo", "owner/repo"}},
		{name: "--log-level after the command is accepted", args: []string{"show", "--log-level", "debug", "--repo", "owner/repo"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, opts := newGitHubServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				// 非公開のリポジトリにし、show がリポジトリ外のワークフローからのアクセスまで読むことを確かめる
				"GET /repos/owner/repo":                                                     githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowAutoMerge: true, Private: true, Admin: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions":                                 {Status: http.StatusOK, Body: actionsPermissionsBody},
				"GET /repos/owner/repo/actions/permissions/selected-actions":                {Status: http.StatusOK, Body: selectedActionsBody},
				"GET /repos/owner/repo/actions/permissions/workflow":                        {Status: http.StatusOK, Body: workflowPermissionsBody},
				"GET /repos/owner/repo/actions/permissions/access":                          githubtest.OK(githubtest.ActionsAccessBody{AccessLevel: "none"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos": githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
				"GET /repos/owner/repo/actions/permissions/artifact-and-log-retention":      githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
				"GET /repos/owner/repo/actions/oidc/customization/sub":                      githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true}.JSON()),
				"GET /repos/owner/repo/actions/variables":                                   githubtest.OK(githubtest.VariablesBody{}.JSON()),
				"GET /repos/owner/repo/environments":                                        githubtest.OK(githubtest.EnvironmentsBody{}.JSON()),
				"GET /repos/owner/repo/vulnerability-alerts":                                {Status: http.StatusNoContent},
				"GET /repos/owner/repo/automated-security-fixes":                            githubtest.OK(githubtest.AutomatedSecurityFixesBody{Enabled: true}.JSON()),
			}))

			code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue})}, opts, tc.args...)
			if code != 0 {
				t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
			}
			if !strings.Contains(stdout, "allow_auto_merge: true") {
				t.Errorf("got stdout %q, want it to contain the observed allow_auto_merge", stdout)
			}
			if stderr != "" {
				t.Errorf("got stderr %q, want empty", stderr)
			}
			wantPaths := []string{
				"/repos/owner/repo",
				"/repos/owner/repo/actions/permissions",
				"/repos/owner/repo/actions/permissions/selected-actions",
				"/repos/owner/repo/actions/permissions/workflow",
				"/repos/owner/repo/actions/permissions/access",
				"/repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos",
				"/repos/owner/repo/actions/permissions/artifact-and-log-retention",
				"/repos/owner/repo/actions/oidc/customization/sub",
				"/repos/owner/repo/actions/variables",
				"/repos/owner/repo/environments",
				"/repos/owner/repo/vulnerability-alerts",
				"/repos/owner/repo/automated-security-fixes",
			}
			got := server.Requests()
			if len(got) != len(wantPaths) {
				t.Fatalf("got requests %+v, want paths %v", got, wantPaths)
			}
			for i, r := range got {
				if r.Method != http.MethodGet || r.Path != wantPaths[i] || !strings.Contains(r.Authorization, ghEnvValue) {
					t.Errorf("got request %d %+v, want GET %s with GH_TOKEN", i, r, wantPaths[i])
				}
			}
			for _, token := range []string{ghEnvValue, githubEnvValue} {
				if strings.Contains(stdout+stderr, token) {
					t.Errorf("got output containing token %q", token)
				}
			}
		})
	}
}

// show の表示が設定ファイルとして読め、観測した値を期待値とする宣言になることを、plan が No changes. を返すことで確かめる。
//
//trace:checks FR-004
func TestShow_OutputReadsAsConfiguration(t *testing.T) {
	for _, tc := range showReadBackCases() {
		t.Run(tc.name, func(t *testing.T) {
			_, opts := newGitHubServer(t, githubtest.Routes(t, tc.routes))
			env := Environment{WorkDir: t.TempDir(), Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}

			code, shown, stderr := runExecute(t, env, opts, "show", "--repo", "owner/repo")
			if code != 0 {
				t.Fatalf("show got exit code %d, want 0 (stderr %q)", code, stderr)
			}
			writeConfig(t, env.WorkDir, "reco.yaml", shown)

			code, stdout, stderr := runExecute(t, env, opts, "plan")
			if code != 0 {
				t.Errorf("plan got exit code %d, want 0 (show wrote %q, stderr %q)", code, shown, stderr)
			}
			if !strings.Contains(stdout, "No changes.") {
				t.Errorf("plan got stdout %q, want No changes. for the configuration %q", stdout, shown)
			}
		})
	}
}

// showReadBackCase は、show の表示を読み戻して確かめる、GitHub の応答の組である。
type showReadBackCase struct {
	name   string
	routes map[string]githubtest.Response
}

// showReadBackCases は、YAML の show が値をコメントにしない形と、コメントにする形の両方を含む応答の組を返す。
func showReadBackCases() []showReadBackCase {
	const environmentName = `prod "a" #1: x`
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	waitTimer := 30
	return []showReadBackCase{
		{
			name: "private repository with selected policy and environments reads back with escaped strings",
			routes: map[string]githubtest.Response{
				"GET /repos/owner/repo": githubtest.OK(githubtest.RepositoryBody{
					ID: 1, DeleteBranchOnMerge: true, AllowSquashMerge: true, AllowUpdateBranch: true, Private: true, Admin: true,
					// 文字列が改行のあとに設定宣言の行を模しても、値の行やコメントの外に出ないこと。
					// GitHub は制御文字を含む説明を保存しないが、Homepage には保存する。
					// 数字だけの Topic の名前も、引用符で囲んで文字列として読み戻せること
					Description: "a \"b\" #c: d",
					Homepage:    "https://example.com/\x00\t\n    general:\n      delete_branch_on_merge: false",
					Topics:      []string{"cli", "2026"},
					IsTemplate:  true, PullRequestCreationPolicy: "collaborators_only",
					// / と # を含むデフォルトブランチも、引用されて同じ名前に読み戻せること。一致するため、ブランチの存在は読まない
					DefaultBranch: "#release/v1",
				}.JSON()),
				"GET /repos/owner/repo/actions/permissions": githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "selected", SHAPinningRequired: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions/selected-actions": githubtest.OK(githubtest.SelectedActionsBody{
					GitHubOwnedAllowed: true, PatternsAllowed: []string{`a"b\c`, "é/*", "#x: y", "\u200b"},
				}.JSON()),
				"GET /repos/owner/repo/actions/permissions/workflow":                        githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "write", CanApprovePullRequestReviews: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions/access":                          githubtest.OK(githubtest.ActionsAccessBody{AccessLevel: "user"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos": githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
				"GET /repos/owner/repo/actions/permissions/artifact-and-log-retention":      githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
				// 既定の形を使わない subject のカスタマイズも、key の並びと use_immutable_subject とともに期待値として読み戻せる
				"GET /repos/owner/repo/actions/oidc/customization/sub": githubtest.OK(githubtest.OIDCSubjectBody{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: true}.JSON()),
				// 改行に続けてキーを模した値も、エスケープした1行の値として読み戻せ、設定宣言の構造を変えない
				"GET /repos/owner/repo/actions/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 2, Variables: []githubtest.VariableBody{
					{Name: "GO_VERSION", Value: "1.27"},
					{Name: "NOTE", Value: "a \"b\" #c\n    general:\n      delete_branch_on_merge: false"},
				}}.JSON()),
				"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 3, Environments: []githubtest.EnvironmentBody{
					// can_admins_bypass は true と false の両方を、設定宣言として読み戻せる
					{ID: 2, Name: environmentName, DeploymentBranchPolicy: selected, CanAdminsBypass: true},
					{ID: 3, Name: "empty", DeploymentBranchPolicy: selected},
					// 待機時間を持たせ、保護設定の項目の行も設定宣言として読み戻せることを確かめる
					{ID: 4, Name: "staging", DeploymentBranchPolicy: &githubtest.DeploymentBranchPolicyBody{ProtectedBranches: true}, WaitTimer: &waitTimer},
				}}.JSON()),
				"GET /repos/owner/repo/environments/" + environmentName + "/deployment-branch-policies": githubtest.OK(githubtest.DeploymentBranchPoliciesBody{TotalCount: 2, Patterns: []githubtest.DeploymentPatternBody{
					{ID: 5, Name: "release/*", Type: "branch"},
					{ID: 6, Name: `v"\*`, Type: "tag"},
				}}.JSON()),
				"GET /repos/owner/repo/environments/empty/deployment-branch-policies": githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON()),
				// Environment Variables も、改行に続けてキーを模した値をエスケープした1行の値として読み戻せ、plan がその Environment の一覧と照合する
				"GET /repos/owner/repo/environments/" + environmentName + "/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 2, Variables: []githubtest.VariableBody{
					{Name: "GO_VERSION", Value: "1.26"},
					{Name: "NOTE", Value: "x\n        deployment_branch_policy:\n          mode: all"},
				}}.JSON()),
				"GET /repos/owner/repo/environments/empty/variables":   githubtest.OK(githubtest.VariablesBody{}.JSON()),
				"GET /repos/owner/repo/environments/staging/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{{Name: "REGION", Value: "eu"}}}.JSON()),
				"GET /repos/owner/repo/vulnerability-alerts":           {Status: http.StatusNoContent},
				// 一時停止中の行末のコメントも、設定宣言として読むことを妨げない
				"GET /repos/owner/repo/automated-security-fixes": githubtest.OK(githubtest.AutomatedSecurityFixesBody{Enabled: true, Paused: true}.JSON()),
			},
		},
		{
			name: "public repository with disabled actions and no environments reads back without the commented lines",
			routes: map[string]githubtest.Response{
				"GET /repos/owner/repo":                                                  githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowMergeCommit: true, AllowRebaseMerge: true, Admin: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions":                              githubtest.OK(`{"enabled": false}`),
				"GET /repos/owner/repo/actions/permissions/workflow":                     githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval": githubtest.OK(githubtest.ForkPullRequestApprovalBody{ApprovalPolicy: "first_time_contributors"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/artifact-and-log-retention":   githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
				"GET /repos/owner/repo/actions/oidc/customization/sub":                   githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true}.JSON()),
				"GET /repos/owner/repo/actions/variables":                                githubtest.OK(githubtest.VariablesBody{}.JSON()),
				"GET /repos/owner/repo/environments":                                     githubtest.OK(githubtest.EnvironmentsBody{}.JSON()),
				"GET /repos/owner/repo/vulnerability-alerts":                             {Status: http.StatusNotFound},
				"GET /repos/owner/repo/automated-security-fixes":                         githubtest.OK(githubtest.AutomatedSecurityFixesBody{}.JSON()),
				"GET /repos/owner/repo/private-vulnerability-reporting":                  githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{Enabled: true}.JSON()),
				// CodeQL Default setup の状態の行は、設定宣言として読める
				"GET /repos/owner/repo/code-scanning/default-setup": githubtest.OK(githubtest.CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"go"}}.JSON()),
				// Ruleset が一つもないときのコメントの行も、設定宣言として読むことを妨げない
				"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{}.JSON()),
			},
		},
		{
			name: "public repository with interpretable rulesets reads back with escaped names and patterns",
			routes: map[string]githubtest.Response{
				"GET /repos/owner/repo":                                                  githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowSquashMerge: true, Admin: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions":                              githubtest.OK(`{"enabled": false}`),
				"GET /repos/owner/repo/actions/permissions/workflow":                     githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval": githubtest.OK(githubtest.ForkPullRequestApprovalBody{ApprovalPolicy: "first_time_contributors"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/artifact-and-log-retention":   githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
				"GET /repos/owner/repo/actions/oidc/customization/sub":                   githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true}.JSON()),
				"GET /repos/owner/repo/actions/variables":                                githubtest.OK(githubtest.VariablesBody{}.JSON()),
				"GET /repos/owner/repo/environments":                                     githubtest.OK(githubtest.EnvironmentsBody{}.JSON()),
				"GET /repos/owner/repo/vulnerability-alerts":                             {Status: http.StatusNotFound},
				"GET /repos/owner/repo/automated-security-fixes":                         githubtest.OK(githubtest.AutomatedSecurityFixesBody{}.JSON()),
				"GET /repos/owner/repo/private-vulnerability-reporting":                  githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{}.JSON()),
				// 構成済みの Default setup は、3設定も期待値として読み戻せる。改行に続けてキーを模した言語も、エスケープした1行の値になり、設定宣言の構造を変えない
				"GET /repos/owner/repo/code-scanning/default-setup": githubtest.OK(githubtest.CodeScanningDefaultSetupBody{
					State: "configured", Languages: []string{"go", "x\n    general:\n      delete_branch_on_merge: false"}, QuerySuite: "extended", ThreatModel: "remote_and_local",
				}.JSON()),
				"GET /repos/owner/repo/rulesets": githubtest.OK(githubtest.RulesetsBody{{ID: 10, Name: `protect "main" #1: x`}, {ID: 11, Name: "empty"}, {ID: 12, Name: "tags"}}.JSON()),
				// 名前とパターンの引用符、#、: も、エスケープした値として読み戻せる。並びは GitHub が返した順のまま
				"GET /repos/owner/repo/rulesets/10": githubtest.OK(githubtest.RulesetBody{
					ID: 10, Name: `protect "main" #1: x`, Target: "branch", Enforcement: "active",
					Include: []string{"~DEFAULT_BRANCH", `refs/heads/a"b #c: d`}, Exclude: []string{"refs/heads/wip/*"},
					BypassActors: []githubtest.BypassActorBody{{ActorType: "DeployKey", BypassMode: "always"}, {ActorType: "RepositoryRole", ActorID: 5, BypassMode: "pull_request"}},
					Rules:        []string{githubtest.DeletionRuleBody, githubtest.PullRequestRuleBody{RequiredApprovingReviewCount: 1, RequiredReviewThreadResolution: true}.JSON()},
				}.JSON()),
				// 空の集合の [] も、設定宣言として読める
				"GET /repos/owner/repo/rulesets/11": githubtest.OK(githubtest.RulesetBody{ID: 11, Name: "empty", Target: "branch", Enforcement: "disabled", Include: []string{}, Exclude: []string{}}.JSON()),
				// Tag Ruleset も、target とタグのパターンを設定宣言として読み戻せる
				"GET /repos/owner/repo/rulesets/12": githubtest.OK(githubtest.RulesetBody{
					ID: 12, Name: "tags", Target: "tag", Enforcement: "active", Include: []string{"~ALL", "refs/tags/v*"}, Exclude: []string{"refs/tags/wip/*"},
					Rules: []string{githubtest.DeletionRuleBody},
				}.JSON()),
			},
		},
		{
			name: "local_only policy without selected actions reads back",
			routes: map[string]githubtest.Response{
				"GET /repos/owner/repo":                                                     githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: true, Private: true, Admin: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions":                                 githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "local_only"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/workflow":                        githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/access":                          githubtest.OK(githubtest.ActionsAccessBody{AccessLevel: "none"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos": githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
				"GET /repos/owner/repo/actions/permissions/artifact-and-log-retention":      githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
				"GET /repos/owner/repo/actions/oidc/customization/sub":                      githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true}.JSON()),
				"GET /repos/owner/repo/actions/variables":                                   githubtest.OK(githubtest.VariablesBody{}.JSON()),
				"GET /repos/owner/repo/environments": githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{
					{ID: 2, Name: "production"},
				}}.JSON()),
				"GET /repos/owner/repo/environments/production/variables": githubtest.OK(githubtest.VariablesBody{}.JSON()),
				"GET /repos/owner/repo/vulnerability-alerts":              {Status: http.StatusNotFound},
				"GET /repos/owner/repo/automated-security-fixes":          githubtest.OK(githubtest.AutomatedSecurityFixesBody{}.JSON()),
			},
		},
		{
			name: "selected policy without patterns reads back with the empty sequence",
			routes: map[string]githubtest.Response{
				"GET /repos/owner/repo":                                                     githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowRebaseMerge: true, AllowUpdateBranch: true, Private: true, Admin: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions":                                 githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "selected"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/selected-actions":                githubtest.OK(githubtest.SelectedActionsBody{VerifiedAllowed: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions/workflow":                        githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/access":                          githubtest.OK(githubtest.ActionsAccessBody{AccessLevel: "none"}.JSON()),
				"GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos": githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
				"GET /repos/owner/repo/actions/permissions/artifact-and-log-retention":      githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
				"GET /repos/owner/repo/actions/oidc/customization/sub":                      githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true}.JSON()),
				"GET /repos/owner/repo/actions/variables":                                   githubtest.OK(githubtest.VariablesBody{}.JSON()),
				"GET /repos/owner/repo/environments":                                        githubtest.OK(githubtest.EnvironmentsBody{}.JSON()),
				"GET /repos/owner/repo/vulnerability-alerts":                                {Status: http.StatusNotFound},
				"GET /repos/owner/repo/automated-security-fixes":                            githubtest.OK(githubtest.AutomatedSecurityFixesBody{}.JSON()),
			},
		},
	}
}

func TestShow_InvalidInput(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "missing --repo", args: []string{"show"}},
		{name: "empty --repo", args: []string{"show", "--repo", ""}},
		{name: "--config is not defined for show", args: []string{"show", "--repo", "owner/repo", "--config", "reco.yaml"}},
		{name: "extra positional argument", args: []string{"show", "--repo", "owner/repo", "extra"}},
		{name: "--auto-approve is not defined for show", args: []string{"show", "--repo", "owner/repo", "--auto-approve"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, opts := newGitHubServer(t, githubtest.OK(repositoryBody))

			code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, tc.args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("got stdout %q, want empty", stdout)
			}
			records := errorRecords(t, stderr)
			if len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Errorf("got ERROR records %v, want one command failed record", records)
			}
			if got := server.Requests(); len(got) != 0 {
				t.Errorf("got %d requests, want none", len(got))
			}
		})
	}
}

//trace:checks FR-003
func TestShow_TokenMissing(t *testing.T) {
	server, opts := newGitHubServer(t, githubtest.OK(repositoryBody))

	code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(nil)}, opts, "show", "--repo", "owner/repo")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("got stdout %q, want empty", stdout)
	}
	records := errorRecords(t, stderr)
	if len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Errorf("got ERROR records %v, want one command failed record", records)
	}
	if got := server.Requests(); len(got) != 0 {
		t.Errorf("got %d requests, want none", len(got))
	}
}

// 観測操作の失敗の種類ごとの文言は internal/github が決めて検証しているため、ここでは失敗が結果として表示されず、
// 対象と理由が stderr に届くことを 1 種類で確かめる。
//
//trace:checks FR-003 FR-004 QR-001
func TestShow_ObservationFailure(t *testing.T) {
	server, opts := newGitHubServer(t, githubtest.Response{Status: http.StatusUnauthorized, Body: `{"message": "Bad credentials"}`})

	code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue})}, opts, "show", "--repo", "owner/repo")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("got stdout %q, want empty", stdout)
	}
	records := errorRecords(t, stderr)
	if len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Fatalf("got ERROR records %v, want one command failed record", records)
	}
	if msg, _ := records[0]["error"].(string); !strings.Contains(msg, "owner/repo") || !strings.Contains(msg, github.ErrUnauthorized.Error()) {
		t.Errorf("got error %q, want it to contain the target and the authentication failure", msg)
	}
	if got := server.Requests(); len(got) != 1 || !strings.Contains(got[0].Authorization, ghEnvValue) {
		t.Errorf("got requests %+v, want one request with GH_TOKEN and no retry with GITHUB_TOKEN", got)
	}
	for _, token := range []string{ghEnvValue, githubEnvValue} {
		if strings.Contains(stdout+stderr, token) {
			t.Errorf("got output containing token %q", token)
		}
	}
}

//trace:checks FR-014
func TestShow_FormatDefaultIsUnchanged(t *testing.T) {
	_, opts := newGitHubServer(t, githubtest.Routes(t, showReadBackCases()[0].routes))
	env := Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}

	omittedCode, omittedStdout, omittedStderr := runExecute(t, env, opts, "show", "--repo", "owner/repo")
	code, stdout, stderr := runExecute(t, env, opts, "show", "--repo", "owner/repo", "--format", "default")
	if code != omittedCode || stdout != omittedStdout || stderr != omittedStderr {
		t.Errorf("--format default got (%d, %q, %q), want the same as the omitted option (%d, %q, %q)", code, stdout, stderr, omittedCode, omittedStdout, omittedStderr)
	}
}

//trace:checks FR-004 FR-014 QR-001
func TestShow_JSON_Success(t *testing.T) {
	_, opts := newGitHubServer(t, githubtest.Routes(t, showReadBackCases()[0].routes))

	code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue})}, opts,
		"show", "--repo", "owner/repo", "--format", "json")
	if code != 0 {
		t.Errorf("got exit code %d, want 0 (stderr %q)", code, stderr)
	}
	if stderr != "" {
		t.Errorf("got stderr %q, want empty", stderr)
	}
	result := decodeSingleJSONObject(t, stdout)
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
		t.Errorf("stdout does not conform to the schema: %v", err)
	}
	if result["status"] != "succeeded" {
		t.Errorf("got status %v, want succeeded", result["status"])
	}
	for _, token := range []string{ghEnvValue, githubEnvValue} {
		if strings.Contains(stdout+stderr, token) {
			t.Errorf("got output containing token %q", token)
		}
	}
}

// JSON の値が、同じ応答に対する YAML の show の値と同じで、YAML が値を示す設定とリポジトリリソースを JSON も値で示すことを確かめる。
// 値の形の規則が YAML の show と JSON の二か所にあるため、片方だけを変えたときに検出する。
//
//trace:checks FR-014 QR-002
func TestShow_JSONAgreesWithDefault(t *testing.T) {
	for _, tc := range showReadBackCases() {
		t.Run(tc.name, func(t *testing.T) {
			_, opts := newGitHubServer(t, githubtest.Routes(t, tc.routes))
			env := Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}
			_, shown, _ := runExecute(t, env, opts, "show", "--repo", "owner/repo")
			_, written, _ := runExecute(t, env, opts, "show", "--repo", "owner/repo", "--format", "json")

			declared := shownRepository(t, shown)
			var result struct {
				Repository struct {
					Settings  []map[string]any `json:"settings"`
					Resources []map[string]any `json:"resources"`
				} `json:"repository"`
			}
			if err := json.Unmarshal([]byte(written), &result); err != nil {
				t.Fatalf("decode %q: %v", written, err)
			}
			for _, element := range result.Repository.Settings {
				yamlValue, inYAML := declaredSetting(declared, element)
				jsonValue, inJSON := element["value"]
				if inYAML != inJSON {
					t.Errorf("setting %v: YAML shows a value %t, JSON shows a value %t", element, inYAML, inJSON)
					continue
				}
				if inJSON && !sameValue(t, yamlValue, jsonValue) {
					t.Errorf("setting %v: YAML value %v, JSON value %v", element, yamlValue, jsonValue)
				}
			}
			// 逆向きに、YAML が値を示す設定が、JSON の要素として現れることを確かめる
			for _, wanted := range declaredSettingElements(declared) {
				if _, inYAML := declaredSetting(declared, wanted); !inYAML {
					continue
				}
				if !slices.ContainsFunc(result.Repository.Settings, func(element map[string]any) bool {
					return element["key"] == wanted["key"] && element["environment"] == wanted["environment"]
				}) {
					t.Errorf("setting %v: YAML shows a value, JSON has no element", wanted)
				}
			}
			for _, group := range result.Repository.Resources {
				yamlItems, inYAML := declaredResources(declared, group)
				jsonItems, inJSON := group["items"].([]any)
				if inYAML != inJSON {
					t.Errorf("resources %v: YAML lists them %t, JSON lists them %t", group, inYAML, inJSON)
					continue
				}
				if inJSON && !sameValue(t, yamlItems, resourceItemsAsDeclared(group["key"], jsonItems)) {
					t.Errorf("resources %v: YAML items %v, JSON items %v", group["key"], yamlItems, jsonItems)
				}
			}
		})
	}
}

func TestShow_JSON_InvalidFormat(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		// 受け付けない値の種類は formatFlag の単体テストが確かめるため、ここでは配線を一つの値で確かめる
		{name: "uppercase JSON", args: []string{"--format", "JSON"}},
		{name: "missing value", args: []string{"--format"}},
		// 出力形式を決める前の失敗では、--format json を指定していても JSON を返さない
		{name: "json with a --repo missing its value", args: []string{"--format", "json", "--repo"}},
		{name: "json with an extra positional argument", args: []string{"--format", "json", "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, opts := newGitHubServer(t, githubtest.OK(repositoryBody))
			args := append([]string{"show", "--repo", "owner/repo"}, tc.args...)

			code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, args...)
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("got stdout %q, want empty", stdout)
			}
			if records := errorRecords(t, stderr); len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Errorf("got ERROR records %v, want one command failed record", records)
			}
			if got := server.Requests(); len(got) != 0 {
				t.Errorf("got %d requests, want none", len(got))
			}
		})
	}
}

// plan と apply は JSON を出せないため、--format を受け付けない。
func TestPlanAndApply_RejectFormat(t *testing.T) {
	for _, command := range []string{"plan", "apply"} {
		t.Run(command, func(t *testing.T) {
			server, opts := newGitHubServer(t, githubtest.OK(repositoryBody))

			code, stdout, stderr := runExecute(t, Environment{WorkDir: t.TempDir(), Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}, opts, command, "--format", "json")
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			if stdout != "" {
				t.Errorf("got stdout %q, want empty", stdout)
			}
			records := errorRecords(t, stderr)
			if len(records) != 1 || !strings.Contains(records[0]["error"].(string), "unknown flag: --format") {
				t.Errorf("got ERROR records %v, want one unknown flag record", records)
			}
			if got := server.Requests(); len(got) != 0 {
				t.Errorf("got %d requests, want none", len(got))
			}
		})
	}
}

// 応答から失敗の種類への対応は internal/github が、種類から語への対応は internal/jsonoutput が確かめている。
// ここでは、観測操作の失敗が観測不能にも途中までの結果にもならず、失敗結果だけになることを、応答の種類ごとに execute から確かめる。
//
//trace:checks FR-004 FR-014 QR-001 QR-002
func TestShow_JSON_ObservationFailure(t *testing.T) {
	rateLimited := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
	})
	cases := []struct {
		name      string
		handler   http.Handler
		wantCause string
	}{
		{name: "401", handler: githubtest.Response{Status: http.StatusUnauthorized, Body: `{"message": "Bad credentials"}`}, wantCause: "unauthorized"},
		{name: "403", handler: githubtest.Response{Status: http.StatusForbidden}, wantCause: "forbidden"},
		{name: "rate limit", handler: rateLimited, wantCause: "rate_limited"},
		{name: "404", handler: githubtest.Response{Status: http.StatusNotFound}, wantCause: "not_found"},
		{name: "redirect", handler: githubtest.Response{Status: http.StatusMovedPermanently}, wantCause: "redirect"},
		{name: "archived repository", handler: githubtest.OK(githubtest.RepositoryBody{ID: 1, Archived: true, Admin: true}.JSON()), wantCause: "archived_repository"},
		{name: "response outside the contract", handler: githubtest.OK(`not json`), wantCause: "unexpected_response"},
		{
			name: "failure after observing part of the repository",
			handler: githubtest.Routes(t, map[string]githubtest.Response{
				"GET /repos/owner/repo":                     githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowAutoMerge: true, Admin: true}.JSON()),
				"GET /repos/owner/repo/actions/permissions": {Status: http.StatusForbidden},
			}),
			wantCause: "forbidden",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, opts := newGitHubServer(t, tc.handler)

			code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue, "GITHUB_TOKEN": githubEnvValue})}, opts,
				"show", "--repo", "owner/repo", "--format", "json")
			if code != 1 {
				t.Errorf("got exit code %d, want 1", code)
			}
			result := decodeSingleJSONObject(t, stdout)
			if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(result); err != nil {
				t.Errorf("stdout does not conform to the schema: %v", err)
			}
			if _, ok := result["repository"]; ok {
				t.Errorf("got stdout %q, want no observation result", stdout)
			}
			records := errorRecords(t, stderr)
			if len(records) != 1 || records[0]["msg"] != "command failed" {
				t.Fatalf("got ERROR records %v, want one command failed record", records)
			}
			want := map[string]any{"code": "observation_failed", "cause": tc.wantCause, "repository": "owner/repo", "message": records[0]["error"]}
			if got := result["error"]; !reflect.DeepEqual(got, want) {
				t.Errorf("got error %v, want %v", got, want)
			}
			for _, token := range []string{ghEnvValue, githubEnvValue} {
				if strings.Contains(stdout+stderr, token) {
					t.Errorf("got output containing token %q", token)
				}
			}
		})
	}
}

//trace:checks FR-003 FR-014
func TestShow_JSON_CredentialsUnavailable(t *testing.T) {
	server, opts := newGitHubServer(t, githubtest.OK(repositoryBody))

	code, stdout, stderr := runExecute(t, Environment{Getenv: fakeGetenv(nil)}, opts, "show", "--repo", "owner/repo", "--format", "json")
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	result := decodeSingleJSONObject(t, stdout)
	records := errorRecords(t, stderr)
	if len(records) != 1 {
		t.Fatalf("got ERROR records %v, want one", records)
	}
	want := map[string]any{"code": "credentials_unavailable", "message": records[0]["error"]}
	if got := result["error"]; !reflect.DeepEqual(got, want) {
		t.Errorf("got error %v, want %v", got, want)
	}
	if got := server.Requests(); len(got) != 0 {
		t.Errorf("got %d requests, want none", len(got))
	}
}

//trace:checks FR-014
func TestShow_JSON_Interrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// 最初の要求の途中で中断し、応答を返さない。中断で終わった要求は、通信の失敗ではなく中断として示す
	_, opts := newGitHubServer(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	}))
	var stdout, stderr bytes.Buffer
	env := Environment{Stdout: &stdout, Stderr: &stderr, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}

	code := execute(ctx, []string{"show", "--repo", "owner/repo", "--format", "json"}, env, testDependencies(opts))
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	result := decodeSingleJSONObject(t, stdout.String())
	if got, _ := result["error"].(map[string]any); got["code"] != "interrupted" || got["cause"] != nil {
		t.Errorf("got error %v, want interrupted without a cause", result["error"])
	}
}

// countingFailingWriter は、書き込みの回数を数え、どの書き込みにも失敗する。
type countingFailingWriter struct {
	err    error
	writes int
}

func (w *countingFailingWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, w.err
}

//trace:checks FR-014
func TestShow_JSON_StdoutWriteFailure(t *testing.T) {
	_, opts := newGitHubServer(t, githubtest.Routes(t, showReadBackCases()[0].routes))
	stdout := &countingFailingWriter{err: errors.New("stdout closed")}
	var stderr bytes.Buffer
	env := Environment{Stdout: stdout, Stderr: &stderr, Getenv: fakeGetenv(map[string]string{"GH_TOKEN": ghEnvValue})}

	code := execute(t.Context(), []string{"show", "--repo", "owner/repo", "--format", "json"}, env, testDependencies(opts))
	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if records := errorRecords(t, stderr.String()); len(records) != 1 || records[0]["msg"] != "command failed" {
		t.Errorf("got ERROR records %v, want one command failed record", records)
	}
	// 書けなかった結果のあとに失敗結果を重ねて書かない
	if stdout.writes != 1 {
		t.Errorf("got %d writes to stdout, want 1", stdout.writes)
	}
}

func TestShow_JSON_HelpIsUnchanged(t *testing.T) {
	env := Environment{Getenv: fakeGetenv(nil)}
	_, want, _ := runExecute(t, env, nil, "show", "--help")
	code, got, _ := runExecute(t, env, nil, "show", "--format", "json", "--help")
	if code != 0 || got != want {
		t.Errorf("got (%d, %q), want (0, %q)", code, got, want)
	}
}

// decodeSingleJSONObject は、stdout が一つの JSON オブジェクトと改行一つだけであることを確かめ、そのオブジェクトを返す。
func decodeSingleJSONObject(t *testing.T, stdout string) map[string]any {
	t.Helper()
	if !strings.HasSuffix(stdout, "}\n") {
		t.Fatalf("got stdout %q, want one JSON object followed by one newline", stdout)
	}
	decoder := json.NewDecoder(strings.NewReader(stdout))
	var result map[string]any
	if err := decoder.Decode(&result); err != nil {
		t.Fatalf("got stdout %q, want one JSON object: %v", stdout, err)
	}
	if decoder.More() {
		t.Fatalf("got stdout %q, want only one JSON object", stdout)
	}
	return result
}

// shownRepository は、YAML の show の表示を設定宣言として読み、リポジトリの宣言を返す。コメントの行は値として現れない。
func shownRepository(t *testing.T, shown string) map[string]any {
	t.Helper()
	var declaration struct {
		Repositories []map[string]any `yaml:"repositories"`
	}
	if err := yaml.Unmarshal([]byte(shown), &declaration); err != nil || len(declaration.Repositories) != 1 {
		t.Fatalf("decode %q: %v", shown, err)
	}
	return declaration.Repositories[0]
}

// declaredSetting は、JSON の設定の要素が指す値を、キーのパスと Environment の名前で宣言から引く。
func declaredSetting(declared map[string]any, element map[string]any) (any, bool) {
	path := strings.Split(element["key"].(string), ".")
	node := declared
	if environment, ok := element["environment"]; ok {
		item, found := namedItem(declared["environments"], environment)
		if !found {
			return nil, false
		}
		node, path = item, path[1:]
	}
	for _, name := range path[:len(path)-1] {
		child, ok := node[name].(map[string]any)
		if !ok {
			return nil, false
		}
		node = child
	}
	value, ok := node[path[len(path)-1]]
	return value, ok
}

// declaredSettingElements は、宣言に現れ得るすべての設定の識別を、JSON の設定の要素の形で返す。Environment の中の設定は、宣言の Environment ごとに返す。
func declaredSettingElements(declared map[string]any) []map[string]any {
	var elements []map[string]any
	for _, key := range setting.Keys() {
		switch {
		case key == setting.RepositoryVariable, key == setting.EnvironmentResource, key == setting.EnvironmentVariable, key == setting.RulesetResource:
			// リポジトリリソースは、まとまりごとに一覧で比べる
		case key.HasEnvironmentName():
			environments, _ := declared["environments"].([]any)
			for _, environment := range environments {
				elements = append(elements, map[string]any{"key": string(key), "environment": environment.(map[string]any)["name"]})
			}
		default:
			elements = append(elements, map[string]any{"key": string(key)})
		}
	}
	return elements
}

// declaredResources は、リポジトリリソースのまとまりが指す一覧を、宣言から引く。YAML の show は空の一覧をコメントにするため、ない一覧は空とみなす。
func declaredResources(declared map[string]any, group map[string]any) (any, bool) {
	var list any
	switch group["key"] {
	case "actions.variables":
		actions, _ := declared["actions"].(map[string]any)
		list = actions["variables"]
	case "environments":
		list = declared["environments"]
	case "environments.variables":
		item, _ := namedItem(declared["environments"], group["environment"])
		list = item["variables"]
	case "rulesets":
		if _, unavailable := group["unavailable_reason"]; unavailable {
			return nil, false
		}
		list = declared["rulesets"]
	}
	items, _ := list.([]any)
	if items == nil {
		items = []any{}
	}
	// Environment の一覧は、名前のほかに中の設定を持つ。中の設定は settings で比べるため、名前だけにする
	if group["key"] == "environments" {
		names := make([]any, len(items))
		for i, item := range items {
			names[i] = map[string]any{"name": item.(map[string]any)["name"]}
		}
		return names, true
	}
	return items, true
}

// resourceItemsAsDeclared は、JSON のリポジトリリソースの要素を、設定宣言の一覧の要素の形にする。
func resourceItemsAsDeclared(key any, items []any) []any {
	declared := make([]any, len(items))
	for i, item := range items {
		element := item.(map[string]any)
		switch key {
		case "actions.variables", "environments.variables":
			declared[i] = map[string]any{"name": element["variable"], "value": element["value"]}
		case "environments":
			declared[i] = map[string]any{"name": element["environment"]}
		case "rulesets":
			value, ok := element["value"].(map[string]any)
			if !ok {
				// 解釈しない部分を含む Ruleset は、YAML でも名前だけを示す
				declared[i] = map[string]any{"name": element["ruleset"]}
				continue
			}
			withName := maps.Clone(value)
			withName["name"] = element["ruleset"]
			declared[i] = withName
		}
	}
	return declared
}

// namedItem は、一覧 list から name の要素を返す。
func namedItem(list any, name any) (map[string]any, bool) {
	items, _ := list.([]any)
	for _, item := range items {
		if m, ok := item.(map[string]any); ok && m["name"] == name {
			return m, true
		}
	}
	return nil, false
}

// sameValue は、YAML から読んだ値と JSON から読んだ値を、JSON の値として比べる。YAML の整数と JSON の数値の型の違いを除くため。
func sameValue(t *testing.T, yamlValue, jsonValue any) bool {
	t.Helper()
	return reflect.DeepEqual(asJSONValue(t, yamlValue), asJSONValue(t, jsonValue))
}

func asJSONValue(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode %v: %v", v, err)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}
