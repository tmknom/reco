package github

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// mergeMethods は、設定の定義のうち、マージ方式をまとめる変更予定のまとめ方のメンバー (UpdateMergeMethods が一つの要求で送る設定) を返す。
func mergeMethods(t *testing.T) []setting.Key {
	t.Helper()
	g, ok := settingdef.All().GroupingOf(setting.AllowSquashMerge)
	if !ok || g.Grouping != settingdef.MergeMethodsGrouping {
		t.Fatalf("GroupingOf(%s) = %+v, %t, want the merge methods grouping", setting.AllowSquashMerge, g, ok)
	}
	return g.Members
}

// TestClientUpdateSetting は、更新操作が変える設定から、その更新要求の送り先と本文を選ぶ規則を確かめる。
//
//trace:checks INV-001 FR-011
func TestClientUpdateSetting(t *testing.T) {
	cases := []struct {
		name        string
		key         setting.Key
		value       setting.Value
		wantRequest string
		wantBody    map[string]any
	}{
		{
			name: "delete_branch_on_merge sends only delete_branch_on_merge", key: setting.DeleteBranchOnMerge, value: setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"delete_branch_on_merge": true},
		},
		{
			name: "allow_auto_merge sends only allow_auto_merge", key: setting.AllowAutoMerge, value: setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"allow_auto_merge": true},
		},
		{
			name: "allow_update_branch sends only allow_update_branch", key: setting.AllowUpdateBranch, value: setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"allow_update_branch": true},
		},
		{
			name: "has_issues sends only has_issues", key: setting.HasIssues, value: setting.BoolValue(false),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"has_issues": false},
		},
		{
			name: "has_projects sends only has_projects", key: setting.HasProjects, value: setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"has_projects": true},
		},
		{
			name: "has_wiki sends only has_wiki", key: setting.HasWiki, value: setting.BoolValue(false),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"has_wiki": false},
		},
		{
			name: "web_commit_signoff_required sends only web_commit_signoff_required", key: setting.WebCommitSignoffRequired, value: setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"web_commit_signoff_required": true},
		},
		{
			name: "description sends only description with JSON escapes", key: setting.Description, value: setting.FreeFormValue("a \"b\" \\ <c> 日本 \U0001F600"),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"description": "a \"b\" \\ <c> 日本 \U0001F600"},
		},
		{
			name: "unset description sends the empty string, not null", key: setting.Description, value: setting.FreeFormValue(""),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"description": ""},
		},
		{
			name: "homepage sends only homepage, keeping control characters", key: setting.Homepage, value: setting.FreeFormValue("https://example.com/\t\n\x00"),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"homepage": "https://example.com/\t\n\x00"},
		},
		{
			name: "topics send the whole declared set in the declared order to the topics endpoint", key: setting.Topics, value: setting.TopicsValue([]string{"go", "cli"}),
			wantRequest: "PUT /repos/owner/repo/topics", wantBody: map[string]any{"names": []any{"go", "cli"}},
		},
		{
			name: "no topics send an empty array, not null", key: setting.Topics, value: setting.TopicsValue(nil),
			wantRequest: "PUT /repos/owner/repo/topics", wantBody: map[string]any{"names": []any{}},
		},
		{
			name: "unset homepage sends the empty string, not null", key: setting.Homepage, value: setting.FreeFormValue(""),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"homepage": ""},
		},
		{
			name: "is_template sends only is_template", key: setting.IsTemplate, value: setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"is_template": true},
		},
		{
			name: "has_pull_requests sends only has_pull_requests", key: setting.HasPullRequests, value: setting.BoolValue(false),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"has_pull_requests": false},
		},
		{
			name: "pull_request_creation_policy sends only pull_request_creation_policy", key: setting.PullRequestCreation,
			value:       setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"pull_request_creation_policy": "collaborators_only"},
		},
		{
			name: "default_branch sends only default_branch, keeping slash and hash", key: setting.DefaultBranch, value: setting.DefaultBranchValue("release/v1#2"),
			wantRequest: "PATCH /repos/owner/repo", wantBody: map[string]any{"default_branch": "release/v1#2"},
		},
		{
			name: "squash_merge_commit sends only the squash merge title and message", key: setting.SquashMergeCommit,
			value:       setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}),
			wantRequest: "PATCH /repos/owner/repo",
			wantBody:    map[string]any{"squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES"},
		},
		{
			name: "merge_commit sends only the merge commit title and message", key: setting.MergeCommit,
			value:       setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
			wantRequest: "PATCH /repos/owner/repo",
			wantBody:    map[string]any{"merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE"},
		},
		{
			name: "enabled sends only enabled", key: setting.ActionsEnabled, value: setting.BoolValue(false),
			wantRequest: "PUT /repos/owner/repo/actions/permissions", wantBody: map[string]any{"enabled": false},
		},
		{
			name: "allowed_actions sends enabled and allowed_actions only", key: setting.AllowedActions,
			value:       setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly),
			wantRequest: "PUT /repos/owner/repo/actions/permissions", wantBody: map[string]any{"enabled": true, "allowed_actions": "local_only"},
		},
		{
			name: "sha_pinning_required sends enabled true and sha_pinning_required only", key: setting.SHAPinningRequired,
			value:       setting.BoolValue(true),
			wantRequest: "PUT /repos/owner/repo/actions/permissions", wantBody: map[string]any{"enabled": true, "sha_pinning_required": true},
		},
		{
			name: "selected_actions sends all three items", key: setting.SelectedActions,
			value:       setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{"b/*", "a/*"}}),
			wantRequest: "PUT /repos/owner/repo/actions/permissions/selected-actions",
			wantBody:    map[string]any{"github_owned_allowed": false, "verified_allowed": true, "patterns_allowed": []any{"b/*", "a/*"}},
		},
		{
			name: "default_workflow_permissions sends only default_workflow_permissions", key: setting.DefaultWorkflowPermissions,
			value:       setting.PermissionLevelValue(setting.PermissionRead),
			wantRequest: "PUT /repos/owner/repo/actions/permissions/workflow", wantBody: map[string]any{"default_workflow_permissions": "read"},
		},
		{
			name: "can_approve_pull_request_reviews sends only can_approve_pull_request_reviews", key: setting.CanApprovePullRequestReviews,
			value:       setting.BoolValue(false),
			wantRequest: "PUT /repos/owner/repo/actions/permissions/workflow", wantBody: map[string]any{"can_approve_pull_request_reviews": false},
		},
		{
			name: "access_level sends only access_level", key: setting.ActionsAccessLevel,
			value:       setting.AccessLevelValue(setting.AccessUser),
			wantRequest: "PUT /repos/owner/repo/actions/permissions/access", wantBody: map[string]any{"access_level": "user"},
		},
		{
			name: "approval_policy sends only approval_policy", key: setting.ForkPullRequestApproval,
			value:       setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
			wantRequest: "PUT /repos/owner/repo/actions/permissions/fork-pr-contributor-approval", wantBody: map[string]any{"approval_policy": "all_external_contributors"},
		},
		{
			name: "fork_pr_workflows_private_repos sends all four items", key: setting.PrivateForkPullRequestWorkflows,
			value: setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
				RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true, RequireApprovalForForkPullRequestWorkflows: true,
			}),
			wantRequest: "PUT /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos",
			wantBody: map[string]any{
				"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false,
				"send_secrets_and_variables": true, "require_approval_for_fork_pr_workflows": true,
			},
		},
		{
			name: "retention days sends only days without the maximum", key: setting.RetentionDays,
			value:       setting.RetentionDaysValue(30),
			wantRequest: "PUT /repos/owner/repo/actions/permissions/artifact-and-log-retention", wantBody: map[string]any{"days": float64(30)},
		},
		{
			name: "oidc subject sends use_default only", key: setting.OIDCSubject,
			value:       setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true}),
			wantRequest: "PUT /repos/owner/repo/actions/oidc/customization/sub", wantBody: map[string]any{"use_default": true},
		},
		{
			name: "secret_scanning true sends only the nested secret_scanning status enabled", key: setting.SecretScanningEnabled,
			value:       setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo",
			wantBody:    map[string]any{"security_and_analysis": map[string]any{"secret_scanning": map[string]any{"status": "enabled"}}},
		},
		{
			name: "secret_scanning false sends only the nested secret_scanning status disabled", key: setting.SecretScanningEnabled,
			value:       setting.BoolValue(false),
			wantRequest: "PATCH /repos/owner/repo",
			wantBody:    map[string]any{"security_and_analysis": map[string]any{"secret_scanning": map[string]any{"status": "disabled"}}},
		},
		{
			name: "push protection true sends only the nested push protection status enabled", key: setting.RepositoryPushProtection,
			value:       setting.BoolValue(true),
			wantRequest: "PATCH /repos/owner/repo",
			wantBody:    map[string]any{"security_and_analysis": map[string]any{"secret_scanning_push_protection": map[string]any{"status": "enabled"}}},
		},
		{
			name: "push protection false sends only the nested push protection status disabled", key: setting.RepositoryPushProtection,
			value:       setting.BoolValue(false),
			wantRequest: "PATCH /repos/owner/repo",
			wantBody:    map[string]any{"security_and_analysis": map[string]any{"secret_scanning_push_protection": map[string]any{"status": "disabled"}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			var bodies []map[string]any
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.Path)
				data, _ := io.ReadAll(r.Body)
				var body map[string]any
				if err := json.Unmarshal(data, &body); err != nil {
					t.Errorf("request body %q is not JSON: %v", data, err)
				}
				bodies = append(bodies, body)
				if r.Method == http.MethodPatch {
					_, _ = w.Write([]byte(repositoryBody))
					return
				}
				if strings.HasSuffix(r.URL.Path, "/topics") {
					_, _ = w.Write([]byte(`{"names":[]}`))
					return
				}
				if strings.HasSuffix(r.URL.Path, "/actions/oidc/customization/sub") {
					w.WriteHeader(http.StatusCreated)
					_, _ = w.Write([]byte("{}"))
					return
				}
				w.WriteHeader(http.StatusNoContent)
			})

			if outcome, err := c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), tc.key, tc.value); err != nil || outcome != UpdateSucceeded {
				t.Fatalf("UpdateSetting() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if want := []string{tc.wantRequest}; !slices.Equal(requests, want) {
				t.Errorf("requests = %v, want %v", requests, want)
			}
			if want := []map[string]any{tc.wantBody}; !reflect.DeepEqual(bodies, want) {
				t.Errorf("request bodies = %v, want %v", bodies, want)
			}
		})
	}

	t.Run("undefined setting panics before sending a request", func(t *testing.T) {
		undefined := setting.Key("general.undefined")
		defer func() {
			if recover() == nil {
				t.Errorf("Update(%q) did not panic", undefined)
			}
		}()
		c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
			t.Error("UpdateSetting() sent a request for an undefined setting")
		})
		_, _ = c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), undefined, setting.BoolValue(true))
	})

	// 担当者、自己承認の禁止、待機時間、管理者による迂回の更新要求は名前との組で引くため、設定の識別だけでは引けず、要求を送る前に止まる。
	for _, key := range []setting.Key{setting.EnvironmentReviewerSet, setting.EnvironmentPreventSelfReview, setting.EnvironmentWaitTimer, setting.EnvironmentAdminBypass} {
		t.Run(string(key)+" panics before sending a request", func(t *testing.T) {
			defer func() {
				if message, ok := recover().(string); !ok || !strings.Contains(message, string(key)) {
					t.Errorf("Update(%q) did not panic naming the setting", key)
				}
			}()
			c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
				t.Errorf("UpdateSetting() sent a request for %q", key)
			})
			_, _ = c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), key, setting.BoolValue(true))
		})
	}

	// Default setup の4設定は UpdateCodeScanningDefaultSetup がまとめて送るため、一つだけを送る経路を持たない。
	for _, key := range []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel} {
		t.Run(string(key)+" panics before sending a request", func(t *testing.T) {
			defer func() {
				if message, ok := recover().(string); !ok || !strings.Contains(message, string(key)) {
					t.Errorf("Update(%q) did not panic naming the setting", key)
				}
			}()
			c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
				t.Errorf("UpdateSetting() sent a request for %q", key)
			})
			_, _ = c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), key, setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))
		})
	}

	// マージ方式は UpdateMergeMethods がまとめて送るため、一つだけを送る経路を持たない。
	for _, key := range mergeMethods(t) {
		t.Run(string(key)+" panics before sending a request", func(t *testing.T) {
			// nil の送り方を呼んだ runtime error ではなく、設定を名指す不変条件の破れで止まることを確かめる
			defer func() {
				if message, ok := recover().(string); !ok || !strings.Contains(message, string(key)) {
					t.Errorf("Update(%q) did not panic naming the setting", key)
				}
			}()
			c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
				t.Errorf("UpdateSetting() sent a request for %q", key)
			})
			_, _ = c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), key, setting.BoolValue(true))
		})
	}
}

// TestClientUpdateMergeMethods は、マージ方式の値を一つの PATCH で送り、渡したマージ方式だけを本文に含めることを確かめる (General の設計の論理的な設定変更と更新操作)。
//
//trace:checks INV-001 FR-011
func TestClientUpdateMergeMethods(t *testing.T) {
	cases := []struct {
		name     string
		allowed  map[setting.Key]bool
		wantBody map[string]any
	}{
		{
			name: "two merge methods are sent in one request with only those fields", allowed: map[setting.Key]bool{setting.AllowSquashMerge: true, setting.AllowMergeCommit: false},
			wantBody: map[string]any{"allow_squash_merge": true, "allow_merge_commit": false},
		},
		{
			name:     "three merge methods are sent in one request",
			allowed:  map[setting.Key]bool{setting.AllowSquashMerge: false, setting.AllowMergeCommit: true, setting.AllowRebaseMerge: false},
			wantBody: map[string]any{"allow_squash_merge": false, "allow_merge_commit": true, "allow_rebase_merge": false},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			var bodies []map[string]any
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.Path)
				data, _ := io.ReadAll(r.Body)
				var body map[string]any
				if err := json.Unmarshal(data, &body); err != nil {
					t.Errorf("request body %q is not JSON: %v", data, err)
				}
				bodies = append(bodies, body)
				_, _ = w.Write([]byte(repositoryBody))
			})

			if outcome, err := c.UpdateMergeMethods(t.Context(), mustReference(t, "owner/repo"), tc.allowed); err != nil || outcome != UpdateSucceeded {
				t.Fatalf("UpdateMergeMethods() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if want := []string{"PATCH /repos/owner/repo"}; !slices.Equal(requests, want) {
				t.Errorf("requests = %v, want %v", requests, want)
			}
			if want := []map[string]any{tc.wantBody}; !reflect.DeepEqual(bodies, want) {
				t.Errorf("request bodies = %v, want %v", bodies, want)
			}
		})
	}

	panics := []struct {
		name    string
		allowed map[setting.Key]bool
	}{
		{name: "no merge method panics before sending a request", allowed: map[setting.Key]bool{}},
		{name: "a setting other than a merge method panics before sending a request", allowed: map[setting.Key]bool{setting.AllowSquashMerge: true, setting.AllowAutoMerge: true}},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("UpdateMergeMethods(%v) did not panic", tc.allowed)
				}
			}()
			c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
				t.Error("UpdateMergeMethods() sent a request")
			})
			_, _ = c.UpdateMergeMethods(t.Context(), mustReference(t, "owner/repo"), tc.allowed)
		})
	}
}

// TestClientUpdateCodeScanningDefaultSetup は、Default setup の設定を一つの PATCH で送り、渡した設定だけを本文に含めることを確かめる (Security の設計の更新方式)。
//
//trace:checks INV-001 FR-011
func TestClientUpdateCodeScanningDefaultSetup(t *testing.T) {
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	cases := []struct {
		name     string
		values   map[setting.Key]setting.Value
		wantBody map[string]any
	}{
		{
			name:     "configured state alone sends only state",
			values:   map[setting.Key]setting.Value{setting.DefaultSetupState: configured},
			wantBody: map[string]any{"state": "configured"},
		},
		{
			name:     "languages alone send only languages in the declared order",
			values:   map[setting.Key]setting.Value{setting.DefaultSetupLanguages: setting.CodeScanningLanguagesValue([]string{"go", "actions"})},
			wantBody: map[string]any{"languages": []any{"go", "actions"}},
		},
		{
			name:     "query suite alone sends only query_suite",
			values:   map[setting.Key]setting.Value{setting.DefaultSetupQuerySuite: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended)},
			wantBody: map[string]any{"query_suite": "extended"},
		},
		{
			name:     "threat model alone sends only threat_model",
			values:   map[setting.Key]setting.Value{setting.DefaultSetupThreatModel: setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal)},
			wantBody: map[string]any{"threat_model": "remote_and_local"},
		},
		{
			name: "state and the three settings are sent in one request",
			values: map[setting.Key]setting.Value{
				setting.DefaultSetupState:       configured,
				setting.DefaultSetupLanguages:   setting.CodeScanningLanguagesValue([]string{"go"}),
				setting.DefaultSetupQuerySuite:  setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteDefault),
				setting.DefaultSetupThreatModel: setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemote),
			},
			wantBody: map[string]any{"state": "configured", "languages": []any{"go"}, "query_suite": "default", "threat_model": "remote"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			var bodies []map[string]any
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.Path)
				data, _ := io.ReadAll(r.Body)
				var body map[string]any
				if err := json.Unmarshal(data, &body); err != nil {
					t.Errorf("request body %q is not JSON: %v", data, err)
				}
				bodies = append(bodies, body)
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"run_id":0,"run_url":""}`))
			})

			if outcome, err := c.UpdateCodeScanningDefaultSetup(t.Context(), mustReference(t, "owner/repo"), tc.values); err != nil || outcome != UpdateSucceeded {
				t.Fatalf("UpdateCodeScanningDefaultSetup() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if want := []string{"PATCH /repos/owner/repo/code-scanning/default-setup"}; !slices.Equal(requests, want) {
				t.Errorf("requests = %v, want %v", requests, want)
			}
			if want := []map[string]any{tc.wantBody}; !reflect.DeepEqual(bodies, want) {
				t.Errorf("request bodies = %v, want %v", bodies, want)
			}
		})
	}

	panics := []struct {
		name   string
		values map[setting.Key]setting.Value
	}{
		{name: "no setting panics before sending a request", values: map[setting.Key]setting.Value{}},
		{name: "a setting outside the default setup panics before sending a request", values: map[setting.Key]setting.Value{setting.DefaultSetupState: configured, setting.SecretScanningEnabled: setting.BoolValue(true)}},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("UpdateCodeScanningDefaultSetup(%v) did not panic", tc.values)
				}
			}()
			c := newTestClient(t, func(http.ResponseWriter, *http.Request) {
				t.Error("UpdateCodeScanningDefaultSetup() sent a request")
			})
			_, _ = c.UpdateCodeScanningDefaultSetup(t.Context(), mustReference(t, "owner/repo"), tc.values)
		})
	}
}

// TestUpdateRequestsMatchUpdateEndpoints は、設定を変える更新要求の宛先を変えて setting.UpdateEndpointOf の対応を直し忘れると
// 失敗するよう、二つの設定が同じパスへ送ることと、同じ更新エンドポイントに対応することの一致を、リポジトリ設定のすべての組で確かめる。
// メソッドは同じ更新エンドポイントでも有効にする PUT と無効にする DELETE で違い得るため、パスで比べる。
//
//trace:checks INV-001 FR-012
func TestUpdateRequestsMatchUpdateEndpoints(t *testing.T) {
	values := map[setting.Key]setting.Value{
		setting.DeleteBranchOnMerge: setting.BoolValue(true),
		setting.AllowAutoMerge:      setting.BoolValue(true),
		setting.AllowSquashMerge:    setting.BoolValue(true),
		setting.AllowMergeCommit:    setting.BoolValue(true),
		setting.AllowRebaseMerge:    setting.BoolValue(true),
		setting.AllowUpdateBranch:   setting.BoolValue(true),
		setting.SquashMergeCommit: setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{
			Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages,
		}),
		setting.MergeCommit:                  setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
		setting.HasIssues:                    setting.BoolValue(false),
		setting.HasProjects:                  setting.BoolValue(true),
		setting.HasWiki:                      setting.BoolValue(false),
		setting.WebCommitSignoffRequired:     setting.BoolValue(true),
		setting.Description:                  setting.FreeFormValue("description"),
		setting.Homepage:                     setting.FreeFormValue("https://example.com/"),
		setting.Topics:                       setting.TopicsValue([]string{"go", "cli"}),
		setting.IsTemplate:                   setting.BoolValue(true),
		setting.HasPullRequests:              setting.BoolValue(false),
		setting.PullRequestCreation:          setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly),
		setting.DefaultBranch:                setting.DefaultBranchValue("main"),
		setting.ActionsEnabled:               setting.BoolValue(false),
		setting.AllowedActions:               setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly),
		setting.SelectedActions:              setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{"a/*"}}),
		setting.SHAPinningRequired:           setting.BoolValue(true),
		setting.DefaultWorkflowPermissions:   setting.PermissionLevelValue(setting.PermissionRead),
		setting.CanApprovePullRequestReviews: setting.BoolValue(false),
		setting.ActionsAccessLevel:           setting.AccessLevelValue(setting.AccessUser),
		setting.ForkPullRequestApproval:      setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
		setting.PrivateForkPullRequestWorkflows: setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
			RunWorkflowsFromForkPullRequests: true,
		}),
		setting.RetentionDays:                        setting.RetentionDaysValue(30),
		setting.OIDCSubject:                          setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true}),
		setting.DependabotAlerts:                     setting.BoolValue(true),
		setting.DependabotSecurityUpdates:            setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled),
		setting.SecretScanningEnabled:                setting.BoolValue(true),
		setting.RepositoryPushProtection:             setting.BoolValue(true),
		setting.PrivateVulnerabilityReportingEnabled: setting.BoolValue(true),
		setting.DefaultSetupState:                    setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured),
		setting.DefaultSetupLanguages:                setting.CodeScanningLanguagesValue([]string{"go"}),
		setting.DefaultSetupQuerySuite:               setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended),
		setting.DefaultSetupThreatModel:              setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal),
	}
	defaultSetup := []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel}

	keys := setting.RepositorySettingUnits()
	paths := make(map[setting.Key]string, len(keys))
	for _, key := range keys {
		value, ok := values[key]
		if !ok {
			t.Fatalf("no value for %s, want one to send its update request", key)
		}
		// 応答は成否を問わず、送った要求の宛先だけを見る
		s := githubtest.NewServer(t, githubtest.Response{Status: http.StatusNoContent})
		c := New(testToken, WithBaseURL(s.URL()))
		switch {
		case slices.Contains(mergeMethods(t), key):
			_, _ = c.UpdateMergeMethods(t.Context(), mustReference(t, "owner/repo"), map[setting.Key]bool{key: value.Bool()})
		case slices.Contains(defaultSetup, key):
			_, _ = c.UpdateCodeScanningDefaultSetup(t.Context(), mustReference(t, "owner/repo"), map[setting.Key]setting.Value{key: value})
		default:
			_, _ = c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), key, value)
		}
		requests := s.Requests()
		if len(requests) != 1 {
			t.Fatalf("%s sent %d requests, want 1", key, len(requests))
		}
		paths[key] = requests[0].Path
	}

	for _, a := range keys {
		for _, b := range keys {
			samePath := paths[a] == paths[b]
			sameEndpoint := setting.UpdateEndpointOf(a).Same(setting.UpdateEndpointOf(b))
			if samePath != sameEndpoint {
				t.Errorf("%s (%s) and %s (%s): same path = %t, same update endpoint = %t, want them equal", a, paths[a], b, paths[b], samePath, sameEndpoint)
			}
		}
	}
}

// TestClientUpdateSettingSecretScanningIgnoresSecurityAndAnalysisInResponse は、Secret scanning の更新の 200 の本文が
// security_and_analysis を含まなくても成功とし、本文でこの項目を確かめないことを確かめる (GitHub API 通信の設計の更新の契約)。
//
//trace:checks FR-011
func TestClientUpdateSettingSecretScanningIgnoresSecurityAndAnalysisInResponse(t *testing.T) {
	const withoutSecurityAndAnalysis = `{"id": 1296269, "name": "repo", "owner": {"login": "owner"}, "private": false, "allow_auto_merge": true, "delete_branch_on_merge": false, "allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": true, "allow_update_branch": false, "squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES", "merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE", "has_issues": true, "has_projects": true, "has_wiki": true, "web_commit_signoff_required": false, "description": null, "homepage": null, "default_branch": "main", "archived": false}`
	for _, key := range []setting.Key{setting.SecretScanningEnabled, setting.RepositoryPushProtection} {
		t.Run(string(key), func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(withoutSecurityAndAnalysis))
			})
			if outcome, err := c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), key, setting.BoolValue(true)); err != nil || outcome != UpdateSucceeded {
				t.Errorf("UpdateSetting() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}
		})
	}
}

// TestEnablementMethod は、有効にするときは PUT、無効にするときは DELETE を選ぶことを確かめる。
//
//trace:checks FR-011
func TestEnablementMethod(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		want    string
	}{
		{name: "enabling is PUT", enabled: true, want: http.MethodPut},
		{name: "disabling is DELETE", enabled: false, want: http.MethodDelete},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := enablementMethod(tc.enabled); got != tc.want {
				t.Errorf("enablementMethod(%t) = %s, want %s", tc.enabled, got, tc.want)
			}
		})
	}
}

// TestClientUpdateSettingEnablement は、有効・無効をメソッドで受ける更新エンドポイントの設定の更新が、期待値でメソッドを変え、本文を送らないことを確かめる。
//
//trace:checks INV-001 FR-011
func TestClientUpdateSettingEnablement(t *testing.T) {
	cases := []struct {
		name       string
		key        setting.Key
		value      setting.Value
		wantMethod string
		wantPath   string
	}{
		{name: "dependabot_alerts true is PUT", key: setting.DependabotAlerts, value: setting.BoolValue(true), wantMethod: http.MethodPut, wantPath: vulnerabilityAlertsPath},
		{name: "dependabot_alerts false is DELETE", key: setting.DependabotAlerts, value: setting.BoolValue(false), wantMethod: http.MethodDelete, wantPath: vulnerabilityAlertsPath},
		{
			name: "dependabot_security_updates enabled is PUT", key: setting.DependabotSecurityUpdates,
			value:      setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled),
			wantMethod: http.MethodPut, wantPath: automatedSecurityFixesPath,
		},
		{
			name: "dependabot_security_updates disabled is DELETE", key: setting.DependabotSecurityUpdates,
			value:      setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled),
			wantMethod: http.MethodDelete, wantPath: automatedSecurityFixesPath,
		},
		{
			name: "private_vulnerability_reporting true is PUT", key: setting.PrivateVulnerabilityReportingEnabled, value: setting.BoolValue(true),
			wantMethod: http.MethodPut, wantPath: privateVulnerabilityReportingPath,
		},
		{
			name: "private_vulnerability_reporting false is DELETE", key: setting.PrivateVulnerabilityReportingEnabled, value: setting.BoolValue(false),
			wantMethod: http.MethodDelete, wantPath: privateVulnerabilityReportingPath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			var gotMethod, gotPath string
			var gotHeader http.Header
			var gotTransferEncoding []string
			var gotContentLength int64
			var gotBody []byte
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				received.Add(1)
				gotMethod, gotPath = r.Method, r.URL.Path
				gotHeader, gotTransferEncoding, gotContentLength = r.Header, r.TransferEncoding, r.ContentLength
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			})

			outcome, err := c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), tc.key, tc.value)
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("UpdateSetting() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
			if gotMethod != tc.wantMethod || gotPath != tc.wantPath {
				t.Errorf("request = %s %s, want %s %s", gotMethod, gotPath, tc.wantMethod, tc.wantPath)
			}
			if len(gotBody) != 0 {
				t.Errorf("request body = %q, want none", gotBody)
			}
			if v, ok := gotHeader["Content-Type"]; ok {
				t.Errorf("Content-Type = %q, want the header absent", v)
			}
			if gotContentLength != 0 || len(gotTransferEncoding) != 0 {
				t.Errorf("Content-Length = %d, Transfer-Encoding = %v, want 0 and none", gotContentLength, gotTransferEncoding)
			}
		})
	}
}

// TestClientUpdateSettingEnablementOutcome は、有効・無効をメソッドで受ける更新エンドポイントの設定の更新が、正常応答の 204 だけを成功とし、
// ほかの 2xx を成否不明、4xx を拒否とすることを確かめる。どの設定も同じ判定を通る。
//
//trace:checks FR-013 INV-005
func TestClientUpdateSettingEnablementOutcome(t *testing.T) {
	keys := []struct {
		key       setting.Key
		value     setting.Value
		operation string
	}{
		{key: setting.DependabotAlerts, value: setting.BoolValue(true), operation: "update dependabot alerts owner/repo: "},
		{key: setting.DependabotSecurityUpdates, value: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), operation: "update dependabot security updates owner/repo: "},
		{key: setting.PrivateVulnerabilityReportingEnabled, value: setting.BoolValue(true), operation: "update private vulnerability reporting owner/repo: "},
	}
	cases := []struct {
		name        string
		status      int
		wantOutcome UpdateOutcome
		wantErr     error
	}{
		{name: "204 is succeeded", status: http.StatusNoContent, wantOutcome: UpdateSucceeded},
		{name: "200 is outcome unknown", status: http.StatusOK, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "422 is rejected", status: http.StatusUnprocessableEntity, wantOutcome: UpdateRejected, wantErr: observation.ErrUnprocessable},
	}
	for _, k := range keys {
		for _, tc := range cases {
			t.Run(string(k.key)+" "+tc.name, func(t *testing.T) {
				var received atomic.Int32
				c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
					received.Add(1)
					w.WriteHeader(tc.status)
				})

				outcome, err := c.UpdateSetting(t.Context(), mustReference(t, "owner/repo"), k.key, k.value)
				if outcome != tc.wantOutcome {
					t.Fatalf("UpdateSetting() outcome = %v, want %v (error %v)", outcome, tc.wantOutcome, err)
				}
				if n := received.Load(); n != 1 {
					t.Errorf("server received %d requests, want 1", n)
				}
				if tc.wantOutcome == UpdateSucceeded {
					if err != nil {
						t.Errorf("UpdateSetting() error = %v, want none", err)
					}
					return
				}
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("error = %v, want it to wrap %v", err, tc.wantErr)
				}
				if !strings.HasPrefix(err.Error(), k.operation) {
					t.Errorf("error = %q, want it to name the operation %q", err, k.operation)
				}
			})
		}
	}
}

// TestUpdateCodeScanningDefaultSetupOutcome は、Default setup の更新が、200 と 202 のどちらも本文によらず成功とし、
// ほかの 2xx を成功とせず、409 を失敗にして送り直さないことを確かめる (Security の設計の更新方式)。
// ほかの 4xx、5xx、応答なしの分類は、どの更新にも共通の規則のため、ここでは確かめない。
//
//trace:checks FR-012 FR-013 INV-005
func TestUpdateCodeScanningDefaultSetupOutcome(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		wantOutcome UpdateOutcome
		wantErr     error
	}{
		{name: "200 with an empty object is succeeded", status: http.StatusOK, body: "{}", wantOutcome: UpdateSucceeded},
		{
			name: "202 with a run is succeeded", status: http.StatusAccepted,
			body:        `{"run_id":42,"run_url":"https://api.github.com/repos/owner/repo/actions/runs/42"}`,
			wantOutcome: UpdateSucceeded,
		},
		{name: "202 with a body that is not JSON is succeeded", status: http.StatusAccepted, body: "accepted", wantOutcome: UpdateSucceeded},
		{name: "204 is outcome unknown", status: http.StatusNoContent, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{
			name: "409 is rejected as a conflict", status: http.StatusConflict, body: `{"message":"Configuration update already in progress."}`,
			wantOutcome: UpdateRejected, wantErr: observation.ErrConflict,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				received.Add(1)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})

			values := map[setting.Key]setting.Value{setting.DefaultSetupState: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)}
			outcome, err := c.UpdateCodeScanningDefaultSetup(t.Context(), mustReference(t, "owner/repo"), values)
			if outcome != tc.wantOutcome {
				t.Fatalf("UpdateCodeScanningDefaultSetup() outcome = %v, want %v (error %v)", outcome, tc.wantOutcome, err)
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
			if tc.wantOutcome == UpdateSucceeded {
				if err != nil {
					t.Errorf("UpdateCodeScanningDefaultSetup() error = %v, want none", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("error = %v, want it to wrap %v", err, tc.wantErr)
			}
			if operation := "update code scanning default setup owner/repo: "; !strings.HasPrefix(err.Error(), operation) {
				t.Errorf("error = %q, want it to name the operation %q", err, operation)
			}
		})
	}
}

// TestUpdateTopicsOutcome は、Topics の更新要求の応答から更新操作の結果を決める規則を確かめる。
//
//trace:checks FR-012 FR-013
func TestUpdateTopicsOutcome(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		wantOutcome UpdateOutcome
		wantErr     error
	}{
		{name: "200 with names is succeeded", status: http.StatusOK, body: `{"names":["cli","go"]}`, wantOutcome: UpdateSucceeded},
		{name: "200 with empty names is succeeded", status: http.StatusOK, body: `{"names":[]}`, wantOutcome: UpdateSucceeded},
		{name: "200 without names is outcome unknown", status: http.StatusOK, body: `{}`, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "200 with null names is outcome unknown", status: http.StatusOK, body: `{"names":null}`, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "200 with a null name is outcome unknown", status: http.StatusOK, body: `{"names":["go",null]}`, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "200 with names that are not an array is outcome unknown", status: http.StatusOK, body: `{"names":"go"}`, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "200 with a body that is not JSON is outcome unknown", status: http.StatusOK, body: "ok", wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "204 is outcome unknown", status: http.StatusNoContent, wantOutcome: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{
			name: "422 is rejected", status: http.StatusUnprocessableEntity, body: `{"message":"Validation Failed"}`,
			wantOutcome: UpdateRejected, wantErr: observation.ErrUnprocessable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				received.Add(1)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})

			outcome, err := c.updateTopics(t.Context(), mustReference(t, "owner/repo"), []string{"go"})
			if outcome != tc.wantOutcome {
				t.Fatalf("updateTopics() outcome = %v, want %v (error %v)", outcome, tc.wantOutcome, err)
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
			if tc.wantOutcome == UpdateSucceeded {
				if err != nil {
					t.Errorf("updateTopics() error = %v, want none", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("error = %v, want it to wrap %v", err, tc.wantErr)
			}
			if operation := "update topics owner/repo: "; !strings.HasPrefix(err.Error(), operation) {
				t.Errorf("error = %q, want it to name the operation %q", err, operation)
			}
		})
	}
}

//trace:checks FR-013
func TestDecodeTopicsUpdateResponse(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		errContains string
	}{
		{name: "missing names is reported as missing fields", body: `{}`, errContains: "missing fields: names"},
		{name: "null names is reported as an unsupported value", body: `{"names": null}`, errContains: "unsupported value: names"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := decodeTopicsUpdateResponse([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) || !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeTopicsUpdateResponse(%s) error = %v, want it to contain %q", tc.body, err, tc.errContains)
			}
		})
	}
}

// TestUpdateRepositoryBool は、送信する要求と本文が、指定したフィールドの項目だけであることを確かめる。
// 設定ごとのフィールド名の選び方は TestClientUpdateSetting が確かめる。
//
//trace:checks FR-011 INV-001
func TestUpdateRepositoryBool(t *testing.T) {
	cases := []struct {
		name  string
		field string
		value bool
		want  map[string]any
	}{
		// フィールドの選び方と値の真偽は TestClientUpdateSetting が設定ごとに確かめる。ここでは要求の形とヘッダーを確かめる
		{name: "field is sent alone as a JSON body with its length", field: "allow_auto_merge", value: true, want: map[string]any{"allow_auto_merge": true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath, gotContentType string
			var gotBody []byte
			var gotContentLength int64
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath, gotContentType, gotContentLength = r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.ContentLength
				gotBody, _ = io.ReadAll(r.Body)
				_, _ = w.Write([]byte(repositoryBody))
			})

			outcome, err := c.updateRepositoryBool(t.Context(), mustReference(t, "owner/repo"), tc.field, tc.value)
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("updateRepositoryBool() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if gotMethod != http.MethodPatch || gotPath != "/repos/owner/repo" {
				t.Errorf("request = %s %s, want PATCH /repos/owner/repo", gotMethod, gotPath)
			}
			if gotContentType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", gotContentType)
			}
			if gotContentLength != int64(len(gotBody)) {
				t.Errorf("Content-Length = %d, want the body length %d", gotContentLength, len(gotBody))
			}
			var got map[string]any
			if err := json.Unmarshal(gotBody, &got); err != nil {
				t.Fatalf("request body %q is not JSON: %v", gotBody, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("request body = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdateRepositoryBoolRejected は、GitHub が拒否した更新を成否不明と取り違えず、再送しないことを確かめる。
// ステータスごとの種類は TestClassifyFailure が、拒否と成否不明の境界は TestUpdateOutcomeOf が確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateRepositoryBoolRejected(t *testing.T) {
	var received atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusUnprocessableEntity)
	})

	outcome, err := c.updateRepositoryBool(t.Context(), mustReference(t, "owner/repo"), "allow_auto_merge", true)
	if outcome != UpdateRejected || !errors.Is(err, observation.ErrUnprocessable) {
		t.Fatalf("updateRepositoryBool() = %v, %v, want %v with %v", outcome, err, UpdateRejected, observation.ErrUnprocessable)
	}
	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
	if !strings.Contains(err.Error(), "owner/repo") {
		t.Errorf("error = %q, want it to name owner/repo", err)
	}
}

// TestUpdateRepositoryBoolOutcomeUnknown は、成否を確認できない応答を成否不明として返し、再送しないことを確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateRepositoryBoolOutcomeUnknown(t *testing.T) {
	var redirected atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Add(1)
	}))
	t.Cleanup(redirectTarget.Close)
	location := redirectTarget.URL + "/repositories/1296269"

	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{
			// send は GetBody を設定しないため、本文付きの 307 には CheckRedirect がなくても net/http が追従しない。追従しないことの検出は 302 が担う
			name: "302 is redirect and is not followed",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusFound)
			},
			want: observation.ErrRedirect,
		},
		{
			name: "307 is redirect and is not followed",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusTemporaryRedirect)
			},
			want: observation.ErrRedirect,
		},
		{
			name: "connection closed without a response is communication failure",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				closeConnection(t, w)
			},
			want: observation.ErrCommunicationFailure,
		},
		{
			name: "200 cut off in the body is communication failure",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "100")
				_, _ = w.Write([]byte(`{"id": 1`))
				w.(http.Flusher).Flush()
				closeConnection(t, w)
			},
			want: observation.ErrCommunicationFailure,
		},
		{
			name: "200 without required fields is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{}`))
			},
			want: observation.ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				received.Add(1)
				tc.handler(w, r)
			})

			outcome, err := c.updateRepositoryBool(t.Context(), mustReference(t, "owner/repo"), "allow_auto_merge", true)
			if outcome != UpdateUnknown || !errors.Is(err, tc.want) {
				t.Fatalf("updateRepositoryBool() = %v, %v, want %v with %v", outcome, err, UpdateUnknown, tc.want)
			}
			// 成否不明は利用者に示す事実のため、error の文言に含める
			if !strings.Contains(err.Error(), "update outcome unknown") {
				t.Errorf("error = %q, want it to state that the update outcome is unknown", err)
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
		})
	}
	if n := redirected.Load(); n != 0 {
		t.Errorf("redirect target received %d requests, want 0", n)
	}
}

// TestUpdateDefaultWorkflowPermissions は、送信する要求と本文が変更対象の項目だけであり、本文のない 204 を成功とすることを確かめる。
//
//trace:checks FR-011 FR-013 INV-001
func TestUpdateDefaultWorkflowPermissions(t *testing.T) {
	cases := []struct {
		name  string
		level setting.PermissionLevel
		want  map[string]any
	}{
		{name: "write sends only default_workflow_permissions write", level: setting.PermissionWrite, want: map[string]any{"default_workflow_permissions": "write"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath, gotContentType string
			var gotBody []byte
			var gotContentLength int64
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath, gotContentType, gotContentLength = r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.ContentLength
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			})

			outcome, err := c.updateDefaultWorkflowPermissions(t.Context(), mustReference(t, "owner/repo"), tc.level)
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("updateDefaultWorkflowPermissions() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if gotMethod != http.MethodPut || gotPath != workflowPermissionsPath {
				t.Errorf("request = %s %s, want PUT %s", gotMethod, gotPath, workflowPermissionsPath)
			}
			if gotContentType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", gotContentType)
			}
			if gotContentLength != int64(len(gotBody)) {
				t.Errorf("Content-Length = %d, want the body length %d", gotContentLength, len(gotBody))
			}
			var got map[string]any
			if err := json.Unmarshal(gotBody, &got); err != nil {
				t.Fatalf("request body %q is not JSON: %v", gotBody, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("request body = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdateCanApprovePullRequestReviews は、本文が変更対象の項目だけであることを確かめる。
// 要求の形と結果の判定は updateDefaultWorkflowPermissions と共有するため、本文だけを確かめる。
//
//trace:checks FR-011 INV-001
func TestUpdateCanApprovePullRequestReviews(t *testing.T) {
	cases := []struct {
		name       string
		canApprove bool
		want       map[string]any
	}{
		{name: "true sends only can_approve_pull_request_reviews true", canApprove: true, want: map[string]any{"can_approve_pull_request_reviews": true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBody []byte
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			})

			outcome, err := c.updateCanApprovePullRequestReviews(t.Context(), mustReference(t, "owner/repo"), tc.canApprove)
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("updateCanApprovePullRequestReviews() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			var got map[string]any
			if err := json.Unmarshal(gotBody, &got); err != nil {
				t.Fatalf("request body %q is not JSON: %v", gotBody, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("request body = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdateWorkflowPermissionsRejected は、GitHub が拒否した PUT を失敗として返し、再送しないことを確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateWorkflowPermissionsRejected(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   error
	}{
		{name: "403 is rejected as forbidden", status: http.StatusForbidden, want: observation.ErrForbidden},
		{name: "404 is rejected as not found", status: http.StatusNotFound, want: observation.ErrNotFound},
		{name: "409 is rejected as conflict", status: http.StatusConflict, want: observation.ErrConflict},
		{name: "422 is rejected as unprocessable", status: http.StatusUnprocessableEntity, want: observation.ErrUnprocessable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				received.Add(1)
				w.WriteHeader(tc.status)
			})

			outcome, err := c.updateDefaultWorkflowPermissions(t.Context(), mustReference(t, "owner/repo"), setting.PermissionRead)
			if outcome != UpdateRejected || !errors.Is(err, tc.want) {
				t.Fatalf("updateDefaultWorkflowPermissions() = %v, %v, want %v with %v", outcome, err, UpdateRejected, tc.want)
			}
			if !strings.Contains(err.Error(), "update workflow permissions owner/repo") {
				t.Errorf("error = %q, want it to name the operation and owner/repo", err)
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
		})
	}
}

// TestUpdateWorkflowPermissionsOutcomeUnknown は、正常応答の 204 以外で成否を確認できない応答を成否不明として返し、再送せず、
// リダイレクトに追従せず、トークンや応答の内容をエラー文言に含めないことを確かめる。
//
//trace:checks FR-013 INV-005 QR-001
func TestUpdateWorkflowPermissionsOutcomeUnknown(t *testing.T) {
	var redirected atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Add(1)
	}))
	t.Cleanup(redirectTarget.Close)
	location := redirectTarget.URL + "/repositories/1296269"
	const bodyMarker = "body-marker"

	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{
			name: "200 is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"default_workflow_permissions":"read","note":"` + bodyMarker + `"}`))
			},
			want: observation.ErrUnexpectedResponse,
		},
		{
			name: "202 is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
			},
			want: observation.ErrUnexpectedResponse,
		},
		{
			// send は GetBody を設定しないため、本文付きの 307 には CheckRedirect がなくても net/http が追従しない。追従しないことの検出は 302 が担う
			name: "302 is redirect and is not followed",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusFound)
			},
			want: observation.ErrRedirect,
		},
		{
			name: "307 is redirect and is not followed",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusTemporaryRedirect)
			},
			want: observation.ErrRedirect,
		},
		{
			name: "connection closed without a response is communication failure",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				closeConnection(t, w)
			},
			want: observation.ErrCommunicationFailure,
		},
		{
			name: "500 is unexpected response",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(bodyMarker))
			},
			want: observation.ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				received.Add(1)
				tc.handler(w, r)
			})

			outcome, err := c.updateDefaultWorkflowPermissions(t.Context(), mustReference(t, "owner/repo"), setting.PermissionRead)
			if outcome != UpdateUnknown || !errors.Is(err, tc.want) {
				t.Fatalf("updateDefaultWorkflowPermissions() = %v, %v, want %v with %v", outcome, err, UpdateUnknown, tc.want)
			}
			for _, secret := range []string{testToken, bodyMarker, location} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error = %q, want it not to contain %q", err, secret)
				}
			}
			if n := received.Load(); n != 1 {
				t.Errorf("server received %d requests, want 1", n)
			}
		})
	}
	if n := redirected.Load(); n != 0 {
		t.Errorf("redirect target received %d requests, want 0", n)
	}
}

// TestUpdateActionsEnabled は、本文が enabled だけで、allowed_actions と sha_pinning_required を送らないことを確かめる。
// 要求の見出しと送り先は、同じ更新エンドポイントの TestUpdateAllowedActions と TestClientUpdateSetting が確かめる。
//
//trace:checks FR-011 INV-001
func TestUpdateActionsEnabled(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		want    map[string]any
	}{
		{name: "true sends only enabled true", enabled: true, want: map[string]any{"enabled": true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBody []byte
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			})

			outcome, err := c.updateActionsEnabled(t.Context(), mustReference(t, "owner/repo"), tc.enabled)
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("updateActionsEnabled() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			var got map[string]any
			if err := json.Unmarshal(gotBody, &got); err != nil {
				t.Fatalf("request body %q is not JSON: %v", gotBody, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("request body = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdateSHAPinningRequired は、false を送るときも enabled が true のままであることを確かめる。
// true を送る形は TestClientUpdateSetting が確かめる。
//
//trace:checks FR-011 INV-001
func TestUpdateSHAPinningRequired(t *testing.T) {
	var gotBody []byte
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	})

	outcome, err := c.updateSHAPinningRequired(t.Context(), mustReference(t, "owner/repo"), false)
	if err != nil || outcome != UpdateSucceeded {
		t.Fatalf("updateSHAPinningRequired() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
	}

	var got map[string]any
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("request body %q is not JSON: %v", gotBody, err)
	}
	if want := map[string]any{"enabled": true, "sha_pinning_required": false}; !reflect.DeepEqual(got, want) {
		t.Errorf("request body = %v, want %v", got, want)
	}
}

// TestUpdateAllowedActions は、要求の形と、本文が enabled: true と allowed_actions だけであることを確かめる。
//
//trace:checks FR-011 FR-013 INV-001
func TestUpdateAllowedActions(t *testing.T) {
	cases := []struct {
		name   string
		policy setting.AllowedActionsPolicy
		want   map[string]any
	}{
		{name: "all sends only enabled true and allowed_actions all", policy: setting.AllowedActionsAll, want: map[string]any{"enabled": true, "allowed_actions": "all"}},
		{name: "selected sends only enabled true and allowed_actions selected", policy: setting.AllowedActionsSelected, want: map[string]any{"enabled": true, "allowed_actions": "selected"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			var gotHeader http.Header
			var gotBody []byte
			var gotContentLength int64
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath, gotHeader, gotContentLength = r.Method, r.URL.Path, r.Header, r.ContentLength
				gotBody, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			})

			outcome, err := c.updateAllowedActions(t.Context(), mustReference(t, "owner/repo"), tc.policy)
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("updateAllowedActions() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if gotMethod != http.MethodPut || gotPath != actionsPermissionsPath {
				t.Errorf("request = %s %s, want PUT %s", gotMethod, gotPath, actionsPermissionsPath)
			}
			headers := map[string]string{
				"Authorization":        "Bearer " + testToken,
				"X-GitHub-Api-Version": "2026-03-10",
				"Content-Type":         "application/json",
			}
			for name, value := range headers {
				if v := gotHeader.Get(name); v != value {
					t.Errorf("header %s = %q, want %q", name, v, value)
				}
			}
			if gotContentLength != int64(len(gotBody)) {
				t.Errorf("Content-Length = %d, want the body length %d", gotContentLength, len(gotBody))
			}
			var got map[string]any
			if err := json.Unmarshal(gotBody, &got); err != nil {
				t.Fatalf("request body %q is not JSON: %v", gotBody, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("request body = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdateAllowedActionsRejected は、GitHub が拒否した更新を失敗として返し、error がこの更新操作と対象を示し、再送しないことを確かめる。
// ステータスごとの種類は TestClassifyFailure が、失敗と成否不明の境界は TestUpdateOutcomeOf が、
// リダイレクトと応答の喪失の扱いは TestUpdateWorkflowPermissionsOutcomeUnknown が確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateAllowedActionsRejected(t *testing.T) {
	var received atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusForbidden)
	})

	outcome, err := c.updateAllowedActions(t.Context(), mustReference(t, "owner/repo"), setting.AllowedActionsAll)
	if outcome != UpdateRejected || !errors.Is(err, observation.ErrForbidden) {
		t.Fatalf("updateAllowedActions() = %v, %v, want %v with %v", outcome, err, UpdateRejected, observation.ErrForbidden)
	}
	if !strings.HasPrefix(err.Error(), "update actions permissions owner/repo: ") {
		t.Errorf("error = %q, want it to start with the operation and owner/repo", err)
	}
	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
}

// TestUpdateAccessLevelRejected は、GitHub が拒否した更新要求を拒否と判定し、操作と対象を error に添えることを確かめる。
//
//trace:checks FR-013
func TestUpdateAccessLevelRejected(t *testing.T) {
	var received atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusUnprocessableEntity)
	})

	outcome, err := c.updateAccessLevel(t.Context(), mustReference(t, "owner/repo"), setting.AccessNone)
	if outcome != UpdateRejected || !errors.Is(err, observation.ErrUnprocessable) {
		t.Fatalf("updateAccessLevel() = %v, %v, want %v with %v", outcome, err, UpdateRejected, observation.ErrUnprocessable)
	}
	if !strings.HasPrefix(err.Error(), "update actions access owner/repo: ") {
		t.Errorf("error = %q, want it to start with the operation and owner/repo", err)
	}
	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
}

// TestUpdateForkPullRequestApprovalPolicyRejected は、GitHub が拒否した更新要求を拒否と判定し、操作と対象を error に添えることを確かめる。
//
//trace:checks FR-013
func TestUpdateForkPullRequestApprovalPolicyRejected(t *testing.T) {
	var received atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusUnprocessableEntity)
	})

	outcome, err := c.updateForkPullRequestApprovalPolicy(t.Context(), mustReference(t, "owner/repo"), setting.ForkPullRequestApprovalFirstTimeContributors)
	if outcome != UpdateRejected || !errors.Is(err, observation.ErrUnprocessable) {
		t.Fatalf("updateForkPullRequestApprovalPolicy() = %v, %v, want %v with %v", outcome, err, UpdateRejected, observation.ErrUnprocessable)
	}
	if !strings.HasPrefix(err.Error(), "update fork pull request approval owner/repo: ") {
		t.Errorf("error = %q, want it to start with the operation and owner/repo", err)
	}
	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
}

// TestUpdateRetentionDaysRejected は、GitHub が拒否した更新要求を拒否と判定し、操作と対象を error に添えることを確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateRetentionDaysRejected(t *testing.T) {
	var received atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusConflict)
	})

	outcome, err := c.updateRetentionDays(t.Context(), mustReference(t, "owner/repo"), 120)
	if outcome != UpdateRejected || !errors.Is(err, observation.ErrConflict) {
		t.Fatalf("updateRetentionDays() = %v, %v, want %v with %v", outcome, err, UpdateRejected, observation.ErrConflict)
	}
	if !strings.HasPrefix(err.Error(), "update retention owner/repo: ") {
		t.Errorf("error = %q, want it to start with the operation and owner/repo", err)
	}
	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
}

// TestUpdatePrivateForkPullRequestWorkflowConditions は、実行条件の4項目をそれぞれのフィールドに入れ、false の項目も省略せずに一つの要求で送ることを確かめる。
//
//trace:checks FR-011 INV-001
func TestUpdatePrivateForkPullRequestWorkflowConditions(t *testing.T) {
	// 各項目が true と false の両方を取り、どの2項目の組も値の並びが異なるようにし、フィールドの入れ違いと定数化を検出する。
	// クライアントは項目の組み合わせを検証しないため、入力検証が拒否する組み合わせも入力にする
	cases := []struct {
		name       string
		conditions setting.PrivateForkPullRequestWorkflowConditions
		want       map[string]any
	}{
		{
			name:       "write tokens are sent without secrets and approval",
			conditions: setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true},
			want: map[string]any{
				"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": true,
				"send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": false,
			},
		},
		{
			name:       "secrets are sent without write tokens and approval",
			conditions: setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true},
			want: map[string]any{
				"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false,
				"send_secrets_and_variables": true, "require_approval_for_fork_pr_workflows": false,
			},
		},
		{
			name:       "approval is sent without running workflows",
			conditions: setting.PrivateForkPullRequestWorkflowConditions{RequireApprovalForForkPullRequestWorkflows: true},
			want: map[string]any{
				"run_workflows_from_fork_pull_requests": false, "send_write_tokens_to_workflows": false,
				"send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": true,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			var bodies [][]byte
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.Path)
				data, _ := io.ReadAll(r.Body)
				bodies = append(bodies, data)
				w.WriteHeader(http.StatusNoContent)
			})

			outcome, err := c.updatePrivateForkPullRequestWorkflowConditions(t.Context(), mustReference(t, "owner/repo"), tc.conditions)
			if err != nil || outcome != UpdateSucceeded {
				t.Fatalf("updatePrivateForkPullRequestWorkflowConditions() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
			}

			if want := []string{"PUT " + privateForkPullRequestWorkflowsPath}; !slices.Equal(requests, want) {
				t.Fatalf("requests = %v, want %v", requests, want)
			}
			var got map[string]any
			if err := json.Unmarshal(bodies[0], &got); err != nil {
				t.Fatalf("request body %q is not JSON: %v", bodies[0], err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("request body = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdatePrivateForkPullRequestWorkflowConditionsRejected は、GitHub が拒否した更新要求を拒否と判定し、操作と対象を error に添えることを確かめる。
//
//trace:checks FR-013
func TestUpdatePrivateForkPullRequestWorkflowConditionsRejected(t *testing.T) {
	var received atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusUnprocessableEntity)
	})

	outcome, err := c.updatePrivateForkPullRequestWorkflowConditions(t.Context(), mustReference(t, "owner/repo"), setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true})
	if outcome != UpdateRejected || !errors.Is(err, observation.ErrUnprocessable) {
		t.Fatalf("updatePrivateForkPullRequestWorkflowConditions() = %v, %v, want %v with %v", outcome, err, UpdateRejected, observation.ErrUnprocessable)
	}
	if !strings.HasPrefix(err.Error(), "update private fork pull request workflows owner/repo: ") {
		t.Errorf("error = %q, want it to start with the operation and owner/repo", err)
	}
	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
}

// TestEncodeSelectedActions は、Selected actions の本文が3項目をすべて含み、許可パターンを受け取った順のまま JSON の規則で送ることを確かめる。
//
//trace:checks FR-011 INV-001
func TestEncodeSelectedActions(t *testing.T) {
	cases := []struct {
		name     string
		criteria setting.SelectedActionsCriteria
		want     map[string]any
	}{
		{
			name:     "three items are sent with patterns in the given order",
			criteria: setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"z/*", "a/*"}},
			want:     map[string]any{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": []any{"z/*", "a/*"}},
		},
		{
			name:     "false items and empty patterns are not omitted",
			criteria: setting.SelectedActionsCriteria{GitHubOwnedAllowed: false, VerifiedAllowed: false, PatternsAllowed: []string{}},
			want:     map[string]any{"github_owned_allowed": false, "verified_allowed": false, "patterns_allowed": []any{}},
		},
		{
			name:     "nil patterns are sent as an empty array",
			criteria: setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: true, PatternsAllowed: nil},
			want:     map[string]any{"github_owned_allowed": true, "verified_allowed": true, "patterns_allowed": []any{}},
		},
		{
			// 引用符、バックスラッシュ、ASCII 以外の文字は Go の %q でも JSON として正しく戻る。%q との違いを検出するのは制御文字である
			name:     "patterns are escaped by the JSON rules",
			criteria: setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: true, PatternsAllowed: []string{"a\"b\\c", "a\x01b", "日本語/*"}},
			want:     map[string]any{"github_owned_allowed": true, "verified_allowed": true, "patterns_allowed": []any{"a\"b\\c", "a\x01b", "日本語/*"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := encodeSelectedActions(tc.criteria)
			var got map[string]any
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatalf("encodeSelectedActions() = %q, not JSON: %v", body, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("encodeSelectedActions() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdateSelectedActions は、要求の形と、本文に encodeSelectedActions の結果を送ることを確かめる。本文の規則は TestEncodeSelectedActions が確かめる。
//
//trace:checks FR-011 FR-013
func TestUpdateSelectedActions(t *testing.T) {
	var gotMethod, gotPath string
	var gotHeader http.Header
	var gotBody []byte
	var gotContentLength int64
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotHeader, gotContentLength = r.Method, r.URL.Path, r.Header, r.ContentLength
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	})

	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"z/*", "a/*"}}
	outcome, err := c.updateSelectedActions(t.Context(), mustReference(t, "owner/repo"), criteria)
	if err != nil || outcome != UpdateSucceeded {
		t.Fatalf("updateSelectedActions() = %v, %v, want %v without error", outcome, err, UpdateSucceeded)
	}

	if gotMethod != http.MethodPut || gotPath != selectedActionsPath {
		t.Errorf("request = %s %s, want PUT %s", gotMethod, gotPath, selectedActionsPath)
	}
	headers := map[string]string{
		"Authorization":        "Bearer " + testToken,
		"X-GitHub-Api-Version": "2026-03-10",
		"Content-Type":         "application/json",
	}
	for name, value := range headers {
		if v := gotHeader.Get(name); v != value {
			t.Errorf("header %s = %q, want %q", name, v, value)
		}
	}
	if gotContentLength != int64(len(gotBody)) {
		t.Errorf("Content-Length = %d, want the body length %d", gotContentLength, len(gotBody))
	}
	var got map[string]any
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("request body %q is not JSON: %v", gotBody, err)
	}
	want := map[string]any{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": []any{"z/*", "a/*"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("request body = %v, want %v", got, want)
	}
}

// TestUpdateSelectedActionsRejected は、GitHub が競合として拒否した更新を失敗として返し、error がこの更新操作と対象を示し、再送しないことを確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateSelectedActionsRejected(t *testing.T) {
	var received atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		received.Add(1)
		w.WriteHeader(http.StatusConflict)
	})

	outcome, err := c.updateSelectedActions(t.Context(), mustReference(t, "owner/repo"), setting.SelectedActionsCriteria{GitHubOwnedAllowed: true})
	if outcome != UpdateRejected || !errors.Is(err, observation.ErrConflict) {
		t.Fatalf("updateSelectedActions() = %v, %v, want %v with %v", outcome, err, UpdateRejected, observation.ErrConflict)
	}
	if !strings.HasPrefix(err.Error(), "update selected actions owner/repo: ") {
		t.Errorf("error = %q, want it to start with the operation and owner/repo", err)
	}
	if n := received.Load(); n != 1 {
		t.Errorf("server received %d requests, want 1", n)
	}
}

// closeConnection は応答を書き終えずに接続を閉じ、応答の喪失を作る。
func closeConnection(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		t.Errorf("Hijack() error = %v", err)
		return
	}
	_ = conn.Close()
}

// TestEncodeOIDCSubjectCustomization は、更新要求の本文が、宣言した項目だけを GitHub の仕様どおりに持つことを確かめる。
//
//trace:checks FR-011 INV-001
func TestEncodeOIDCSubjectCustomization(t *testing.T) {
	cases := []struct {
		name          string
		customization setting.OIDCSubjectCustomization
		want          map[string]any
	}{
		{
			name:          "default form without immutable sends use_default only",
			customization: setting.OIDCSubjectCustomization{UseDefault: true},
			want:          map[string]any{"use_default": true},
		},
		{
			name:          "default form with immutable true sends it",
			customization: setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(true)},
			want:          map[string]any{"use_default": true, "use_immutable_subject": true},
		},
		{
			name:          "default form with immutable false still sends it",
			customization: setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(false)},
			want:          map[string]any{"use_default": true, "use_immutable_subject": false},
		},
		{
			name:          "claim keys are sent in the written order",
			customization: setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context", "actor"}},
			want:          map[string]any{"use_default": false, "include_claim_keys": []any{"repo", "context", "actor"}},
		},
		{
			name:          "claim keys with immutable send all three items",
			customization: setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo"}, UseImmutableSubject: new(true)},
			want:          map[string]any{"use_default": false, "include_claim_keys": []any{"repo"}, "use_immutable_subject": true},
		},
		{
			name:          "nil claim keys outside the default form send an empty array",
			customization: setting.OIDCSubjectCustomization{},
			want:          map[string]any{"use_default": false, "include_claim_keys": []any{}},
		},
		{
			name:          "claim keys inside the default form are not sent",
			customization: setting.OIDCSubjectCustomization{UseDefault: true, IncludeClaimKeys: []string{"repo"}},
			want:          map[string]any{"use_default": true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]any
			if err := json.Unmarshal(encodeOIDCSubjectCustomization(tc.customization), &got); err != nil {
				t.Fatalf("encodeOIDCSubjectCustomization() is not a JSON object: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("encodeOIDCSubjectCustomization() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestUpdateOIDCSubjectCustomization は、応答の判定が正常応答 201 だけを成功とし、そのほかの 2xx を成否不明とすることを確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateOIDCSubjectCustomization(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		want    UpdateOutcome
		wantErr error
	}{
		{name: "201 with an empty object is success", status: http.StatusCreated, body: "{}", want: UpdateSucceeded},
		{name: "201 with another body is success", status: http.StatusCreated, body: "not json", want: UpdateSucceeded},
		{name: "204 is outcome unknown", status: http.StatusNoContent, want: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
		{name: "200 is outcome unknown", status: http.StatusOK, body: "{}", want: UpdateUnknown, wantErr: observation.ErrUnexpectedResponse},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests []string
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Method+" "+r.URL.Path)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			outcome, err := c.updateOIDCSubjectCustomization(t.Context(), mustReference(t, "owner/repo"), setting.OIDCSubjectCustomization{UseDefault: true})
			if outcome != tc.want || !errors.Is(err, tc.wantErr) {
				t.Fatalf("updateOIDCSubjectCustomization() = %v, %v, want %v with %v", outcome, err, tc.want, tc.wantErr)
			}
			if want := []string{"PUT /repos/owner/repo/actions/oidc/customization/sub"}; !slices.Equal(requests, want) {
				t.Errorf("requests = %v, want %v", requests, want)
			}
		})
	}
}

// TestUpdateOIDCSubjectCustomizationRejected は、GitHub が拒否した更新要求を拒否と判定し、操作と対象を error に添えることを確かめる。
//
//trace:checks FR-013 INV-005
func TestUpdateOIDCSubjectCustomizationRejected(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnprocessableEntity} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
			})
			outcome, err := c.updateOIDCSubjectCustomization(t.Context(), mustReference(t, "owner/repo"), setting.OIDCSubjectCustomization{UseDefault: true})
			if outcome != UpdateRejected || err == nil {
				t.Fatalf("updateOIDCSubjectCustomization() = %v, %v, want %v with an error", outcome, err, UpdateRejected)
			}
			if !strings.HasPrefix(err.Error(), "update oidc subject owner/repo: ") {
				t.Errorf("error = %q, want it to start with the operation and owner/repo", err)
			}
		})
	}
}
