package configuration

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestDocumentPermissions は、Actions の有効状態、allowed_actions、selected_actions、sha_pinning_required の組み合わせの規則と、判定の順序を確かめる。
// 拒否のケースは、受理される selected の入力 (selected) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentPermissions(t *testing.T) {
	const selected = "allowed_actions: selected\nselected_actions:\n  github_owned_allowed: true\n  verified_allowed: false\n  patterns_allowed: [a/*, b/*]\n"
	criteria := func(patterns []string) ActionsPermissions {
		return ActionsPermissions{
			AllowedActions:  new(setting.AllowedActionsSelected),
			SelectedActions: &setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: patterns},
		}
	}
	cases := []struct {
		name string
		src  string
		want ActionsPermissions
		// wantPath は error の先頭に付く、問題の箇所のパス。パスの直後の " (" まで照合する。
		wantPath   string
		wantReason string
	}{
		{name: "all without selected_actions is read, leaving selected_actions omitted", src: "allowed_actions: all\n", want: ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll)}},
		{name: "local_only without selected_actions is read, leaving selected_actions omitted", src: "allowed_actions: local_only\n", want: ActionsPermissions{AllowedActions: new(setting.AllowedActionsLocalOnly)}},
		{name: "selected with all three items is read as one group", src: selected, want: criteria([]string{"a/*", "b/*"})},
		{name: "empty patterns_allowed is read as non-nil empty", src: strings.Replace(selected, "[a/*, b/*]", "[]", 1), want: criteria([]string{})},
		{
			name:       "selected without selected_actions is rejected naming the three items",
			src:        "allowed_actions: selected\n",
			wantPath:   "P",
			wantReason: `allowed_actions "selected" requires selected_actions with github_owned_allowed, verified_allowed, patterns_allowed`,
		},
		{
			name:       "all with selected_actions is rejected at selected_actions",
			src:        strings.Replace(selected, "allowed_actions: selected", "allowed_actions: all", 1),
			wantPath:   "P.selected_actions",
			wantReason: `selected_actions is allowed only when allowed_actions is "selected"; got allowed_actions "all"`,
		},
		{
			name:       "local_only with selected_actions is rejected at selected_actions",
			src:        strings.Replace(selected, "allowed_actions: selected", "allowed_actions: local_only", 1),
			wantPath:   "P.selected_actions",
			wantReason: `got allowed_actions "local_only"`,
		},
		{
			name:       "selected_actions without allowed_actions is rejected",
			src:        strings.Replace(selected, "allowed_actions: selected\n", "", 1),
			wantPath:   "P",
			wantReason: `selected_actions requires allowed_actions "selected"`,
		},
		{
			name:       "all with invalid selected_actions contents is rejected by the combination, not the contents",
			src:        "allowed_actions: all\nselected_actions:\n  sha_pinning_required: true\n",
			wantPath:   "P.selected_actions",
			wantReason: "selected_actions is allowed only when",
		},
		{
			name:       "undefined allowed_actions with selected_actions is rejected by the value first",
			src:        strings.Replace(selected, "allowed_actions: selected", "allowed_actions: none", 1),
			wantPath:   "P.allowed_actions",
			wantReason: `must be all, local_only, or selected; got "none"`,
		},
		{name: "empty permissions is rejected", src: "{}\n", wantPath: "P", wantReason: "must not be empty"},
		{name: "unknown key is rejected", src: selected + "unknown: true\n", wantPath: "P", wantReason: `unknown key "unknown"; expected enabled, allowed_actions, selected_actions, sha_pinning_required`},
		{name: "enabled true alone is read as the enabled state", src: "enabled: true\n", want: ActionsPermissions{Enabled: new(true)}},
		{name: "enabled false alone is read as the enabled state", src: "enabled: false\n", want: ActionsPermissions{Enabled: new(false)}},
		{name: "enabled true with all is read the same as all alone", src: "enabled: true\nallowed_actions: all\n", want: ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll)}},
		{name: "enabled true with selected is read the same as selected alone", src: "enabled: true\n" + selected, want: criteria([]string{"a/*", "b/*"})},
		{
			name:       "enabled false with selected_actions alone is rejected by the enabled combination first",
			src:        "enabled: false\n" + strings.Replace(selected, "allowed_actions: selected\n", "", 1),
			wantPath:   "P",
			wantReason: "enabled false cannot be declared with selected_actions",
		},
		{
			name:       "enabled false with undefined allowed_actions is rejected by the combination, not the value",
			src:        "enabled: false\nallowed_actions: none\n",
			wantPath:   "P",
			wantReason: "enabled false cannot be declared with allowed_actions",
		},
		{
			name:       "quoted enabled with allowed_actions is rejected at enabled",
			src:        "enabled: \"true\"\nallowed_actions: all\n",
			wantPath:   "P.enabled",
			wantReason: "must be true or false",
		},
		{
			name:       "enabled true with selected_actions alone is rejected for missing allowed_actions",
			src:        "enabled: true\n" + strings.Replace(selected, "allowed_actions: selected\n", "", 1),
			wantPath:   "P",
			wantReason: `selected_actions requires allowed_actions "selected"`,
		},
		{name: "sha_pinning_required alone is read without allowed_actions", src: "sha_pinning_required: true\n", want: ActionsPermissions{SHAPinningRequired: new(true)}},
		{name: "enabled true with sha_pinning_required reads both", src: "enabled: true\nsha_pinning_required: false\n", want: ActionsPermissions{Enabled: new(true), SHAPinningRequired: new(false)}},
		{name: "all with sha_pinning_required reads both", src: "allowed_actions: all\nsha_pinning_required: true\n", want: ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll), SHAPinningRequired: new(true)}},
		{
			name:       "enabled false with sha_pinning_required is rejected naming it",
			src:        "enabled: false\nsha_pinning_required: true\n",
			wantPath:   "P",
			wantReason: "enabled false cannot be declared with sha_pinning_required",
		},
		{
			name:       "enabled false with every other key is rejected naming them in the configuration order",
			src:        "enabled: false\nsha_pinning_required: true\n" + selected,
			wantPath:   "P",
			wantReason: "enabled false cannot be declared with allowed_actions, selected_actions, sha_pinning_required",
		},
		{
			name:       "enabled false with quoted sha_pinning_required is rejected by the combination, not the value",
			src:        "enabled: false\nsha_pinning_required: \"true\"\n",
			wantPath:   "P",
			wantReason: "enabled false cannot be declared with sha_pinning_required",
		},
		{
			name:       "quoted sha_pinning_required is rejected at sha_pinning_required",
			src:        "sha_pinning_required: \"true\"\n",
			wantPath:   "P.sha_pinning_required",
			wantReason: "must be true or false",
		},
		{name: "duplicate allowed_actions is rejected", src: selected + "allowed_actions: all\n", wantPath: "P", wantReason: `duplicate key "allowed_actions"`},
		{
			name:       "selected_actions without a value is rejected rather than read as omitted",
			src:        "allowed_actions: selected\nselected_actions:\n",
			wantPath:   "P.selected_actions",
			wantReason: "must not be null",
		},
		{
			name:       "invalid selected_actions contents are rejected at selected_actions",
			src:        strings.Replace(selected, "verified_allowed: false\n  ", "", 1),
			wantPath:   "P.selected_actions",
			wantReason: "missing verified_allowed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.permissions(doc.root, "P")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("permissions() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("permissions() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("permissions() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("permissions() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("permissions() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-001
func TestDocumentSelectedActions(t *testing.T) {
	const all = "github_owned_allowed: true\nverified_allowed: false\npatterns_allowed: [a/*]\n"
	cases := []struct {
		name       string
		src        string
		want       setting.SelectedActionsCriteria
		wantReason string
	}{
		{name: "three items are read into their own fields", src: all, want: setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"a/*"}}},
		{name: "swapped bool values are read into their own fields", src: "github_owned_allowed: false\nverified_allowed: true\npatterns_allowed: []\n", want: setting.SelectedActionsCriteria{GitHubOwnedAllowed: false, VerifiedAllowed: true, PatternsAllowed: []string{}}},
		{name: "missing verified_allowed is rejected naming it", src: strings.Replace(all, "verified_allowed: false\n", "", 1), wantReason: "missing verified_allowed; selected_actions requires all of github_owned_allowed, verified_allowed, patterns_allowed"},
		{name: "only github_owned_allowed is rejected naming both missing items in definition order", src: "github_owned_allowed: true\n", wantReason: "missing verified_allowed, patterns_allowed; selected_actions requires all of"},
		{name: "unknown key is rejected", src: all + "sha_pinning_required: true\n", wantReason: `unknown key "sha_pinning_required"; expected github_owned_allowed, verified_allowed, patterns_allowed`},
		{name: "duplicate key is rejected", src: all + "verified_allowed: true\n", wantReason: `duplicate key "verified_allowed"`},
		{name: "empty mapping is rejected", src: "{}\n", wantReason: "must not be empty"},
		{name: "invalid github_owned_allowed is rejected at the item", src: strings.Replace(all, "github_owned_allowed: true", "github_owned_allowed: yes", 1), wantReason: "S.github_owned_allowed (line 1, column 23): must be true or false"},
		{name: "invalid bool is rejected at the item", src: strings.Replace(all, "verified_allowed: false", "verified_allowed: no", 1), wantReason: "S.verified_allowed (line 2, column 19): must be true or false"},
		{name: "invalid patterns is rejected at the item", src: strings.Replace(all, "[a/*]", "a/*", 1), wantReason: "S.patterns_allowed (line 3, column 19): must be a sequence"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.selectedActions(doc.root, "S")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("selectedActions() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("selectedActions() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("selectedActions() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentPrivateForkPullRequestWorkflows は、実行条件の4項目がすべて必須であることと、
// 実行を許可しないまま、ほかの3項目のどれかを有効にする組み合わせの拒否、判定の順序を確かめる。
//
//trace:checks FR-001
func TestDocumentPrivateForkPullRequestWorkflows(t *testing.T) {
	const enabled = "run_workflows_from_fork_pull_requests: true\nsend_write_tokens_to_workflows: false\nsend_secrets_and_variables: true\nrequire_approval_for_fork_pr_workflows: false\n"
	const disabled = "run_workflows_from_fork_pull_requests: false\nsend_write_tokens_to_workflows: false\nsend_secrets_and_variables: false\nrequire_approval_for_fork_pr_workflows: false\n"
	cases := []struct {
		name       string
		src        string
		want       setting.PrivateForkPullRequestWorkflowConditions
		wantReason string
	}{
		{name: "four items are read into their own fields", src: enabled, want: setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}},
		{name: "swapped bool values are read into their own fields", src: "run_workflows_from_fork_pull_requests: true\nsend_write_tokens_to_workflows: true\nsend_secrets_and_variables: false\nrequire_approval_for_fork_pr_workflows: true\n", want: setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true, RequireApprovalForForkPullRequestWorkflows: true}},
		{name: "all false is valid", src: disabled, want: setting.PrivateForkPullRequestWorkflowConditions{}},
		{name: "only two items are rejected naming both missing items in definition order", src: "run_workflows_from_fork_pull_requests: true\nsend_secrets_and_variables: false\n", wantReason: "missing send_write_tokens_to_workflows, require_approval_for_fork_pr_workflows; fork_pr_workflows_private_repos requires all of run_workflows_from_fork_pull_requests, send_write_tokens_to_workflows, send_secrets_and_variables, require_approval_for_fork_pr_workflows"},
		{name: "unknown key is rejected listing the four items", src: enabled + "approval_policy: all_external_contributors\n", wantReason: `unknown key "approval_policy"; expected run_workflows_from_fork_pull_requests, send_write_tokens_to_workflows, send_secrets_and_variables, require_approval_for_fork_pr_workflows`},
		{name: "run disabled with write tokens enabled is rejected naming it", src: strings.Replace(disabled, "send_write_tokens_to_workflows: false", "send_write_tokens_to_workflows: true", 1), wantReason: "P (line 1, column 1): run_workflows_from_fork_pull_requests false cannot be declared with send_write_tokens_to_workflows true; GitHub saves them as false"},
		{name: "run disabled with two items enabled is rejected naming both in definition order", src: "run_workflows_from_fork_pull_requests: false\nsend_write_tokens_to_workflows: false\nsend_secrets_and_variables: true\nrequire_approval_for_fork_pr_workflows: true\n", wantReason: "cannot be declared with send_secrets_and_variables true, require_approval_for_fork_pr_workflows true;"},
		{name: "invalid value is reported before the combination", src: "run_workflows_from_fork_pull_requests: \"false\"\nsend_write_tokens_to_workflows: false\nsend_secrets_and_variables: true\nrequire_approval_for_fork_pr_workflows: false\n", wantReason: "P.run_workflows_from_fork_pull_requests (line 1, column 40): must be true or false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.privateForkPullRequestWorkflows(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("privateForkPullRequestWorkflows() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("privateForkPullRequestWorkflows() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("privateForkPullRequestWorkflows() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentRetention は、保持日数を正の整数だけで受け付け、上限は確かめないことを確かめる。
// 整数の表記 (引用符、小数、符号) の規則は intValue のテストが確かめるため、intValue の誤りを返すつなぎ目だけを確かめる。
//
//trace:checks FR-001
func TestDocumentRetention(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		want       int
		wantReason string
	}{
		{name: "one day is the smallest accepted value", src: "days: 1\n", want: 1},
		{name: "days above any maximum on GitHub is accepted because the maximum is observed", src: "days: 99999\n", want: 99999},
		{name: "zero days is rejected as not a positive integer", src: "days: 0\n", wantReason: "P.days (line 1, column 7): must be a positive integer; got 0"},
		{name: "quoted days is rejected as not an integer", src: "days: \"30\"\n", wantReason: `P.days (line 1, column 7): must be an integer; got "30"`},
		{name: "unknown key is rejected listing days", src: "days: 30\nmaximum_allowed_days: 90\n", wantReason: `unknown key "maximum_allowed_days"; expected days`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.retention(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("retention() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("retention() error = %v", err)
			}
			if got.Days == nil || *got.Days != tc.want {
				t.Errorf("retention() = %+v, want days %d", got, tc.want)
			}
		})
	}
}

// TestDocumentOIDCSubject は、use_default と include_claim_keys の組み合わせの規則と、判定の順序 (キーの集合、use_default の値、組み合わせ、key の値、use_immutable_subject の値) を確かめる。
// key の要素の形式と重複の規則は claimKeys のテストが確かめるため、ここでは key の値の誤りが組み合わせの後に示されることだけを確かめる。
// 拒否のケースは、受理される入力の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentOIDCSubject(t *testing.T) {
	const notAllowed = "include_claim_keys is not allowed when use_default is true; GitHub does not save it"
	cases := []struct {
		name       string
		src        string
		want       setting.OIDCSubjectCustomization
		wantReason string
	}{
		{name: "use_default true alone has no keys and omits immutable", src: "use_default: true\n", want: setting.OIDCSubjectCustomization{UseDefault: true}},
		{name: "use_immutable_subject false is read as a non-nil false", src: "use_default: true\nuse_immutable_subject: false\n", want: setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(false)}},
		{name: "keys are kept in declaration order", src: "use_default: false\ninclude_claim_keys: [repo, context]\n", want: setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}}},
		{name: "keys with immutable are read into three items", src: "use_default: false\ninclude_claim_keys: [repo]\nuse_immutable_subject: true\n", want: setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo"}, UseImmutableSubject: new(true)}},
		{name: "use_default false without keys is rejected at the mapping", src: "use_default: false\n", wantReason: "P (line 1, column 1): use_default false requires include_claim_keys with at least one claim key"},
		{name: "use_default false with immutable only is rejected at the mapping", src: "use_default: false\nuse_immutable_subject: true\n", wantReason: "P (line 1, column 1): use_default false requires include_claim_keys with at least one claim key"},
		{name: "use_default false with empty keys is rejected at the keys", src: "use_default: false\ninclude_claim_keys: []\n", wantReason: "P.include_claim_keys (line 2, column 21): must not be empty"},
		{name: "use_default true with keys is rejected at the keys", src: "use_default: true\ninclude_claim_keys: [repo]\n", wantReason: "P.include_claim_keys (line 2, column 21): " + notAllowed},
		{name: "use_default true with empty keys is rejected as declared keys", src: "use_default: true\ninclude_claim_keys: []\n", wantReason: "P.include_claim_keys (line 2, column 21): " + notAllowed},
		{name: "use_default true with a non-sequence keys value is rejected as declared keys", src: "use_default: true\ninclude_claim_keys: repo\n", wantReason: "P.include_claim_keys (line 2, column 21): " + notAllowed},
		{name: "use_default true with an invalid key is rejected as declared keys before the key value", src: "use_default: true\ninclude_claim_keys: [a-b]\n", wantReason: notAllowed},
		{name: "missing use_default is rejected", src: "use_immutable_subject: true\n", wantReason: `missing key "use_default"`},
		{name: "unknown key is rejected listing the three keys in definition order", src: "use_default: true\nsub_claim_prefix: x\n", wantReason: `unknown key "sub_claim_prefix"; expected use_default, include_claim_keys, use_immutable_subject`},
		{name: "invalid use_default is reported before the combination", src: "use_default: yes\ninclude_claim_keys: [repo]\n", wantReason: "P.use_default (line 1, column 14): must be true or false"},
		{name: "keys that are not a sequence are rejected when use_default is false", src: "use_default: false\ninclude_claim_keys: repo\n", wantReason: "P.include_claim_keys (line 2, column 21): must be a sequence"},
		{name: "an invalid key is rejected at the element", src: "use_default: false\ninclude_claim_keys: [repo, a-b]\n", wantReason: "P.include_claim_keys[1] (line 2, column 28): must consist of ASCII letters, digits, and underscores"},
		{name: "quoted immutable is rejected at the item", src: "use_default: true\nuse_immutable_subject: \"true\"\n", wantReason: "P.use_immutable_subject (line 2, column 24): must be true or false"},
		{name: "invalid keys are reported before invalid immutable", src: "use_default: false\ninclude_claim_keys: [a-b]\nuse_immutable_subject: yes\n", wantReason: "P.include_claim_keys[0]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.oidcSubject(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("oidcSubject() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("oidcSubject() error = %v", err)
			}
			if got.Customization == nil || !reflect.DeepEqual(*got.Customization, tc.want) {
				t.Errorf("oidcSubject() = %+v, want %+v", got.Customization, tc.want)
			}
		})
	}
}

// TestDocumentClaimKeys は、claim key の形式と、重複の判定が完全一致であることを確かめる。
//
//trace:checks FR-001
func TestDocumentClaimKeys(t *testing.T) {
	const format = "must consist of ASCII letters, digits, and underscores"
	cases := []struct {
		name       string
		src        string
		want       []string
		wantReason string
	}{
		{name: "keys are kept in declaration order", src: "[repo, context]\n", want: []string{"repo", "context"}},
		{name: "keys that differ only in letter case are not duplicates", src: "[repo, Repo]\n", want: []string{"repo", "Repo"}},
		{name: "quoted key is the same as an unquoted key", src: "[\"repo\"]\n", want: []string{"repo"}},
		{name: "empty key is rejected", src: "[\"\"]\n", wantReason: "P[0] (line 1, column 2): " + format + `; got ""`},
		{name: "hyphen is rejected", src: "[repo, a-b]\n", wantReason: "P[1] (line 1, column 8): " + format + `; got "a-b"`},
		{name: "newline is rejected", src: `["a\nb"]` + "\n", wantReason: format + `; got "a\nb"`},
		{name: "duplicate is rejected at the later element naming the earlier one", src: "[repo, context, repo]\n", wantReason: `P[2] (line 1, column 17): duplicate claim key "repo"; same as P[0]`},
		{name: "duplicate is judged after YAML escapes are resolved", src: "[repo, \"r\\x65po\"]\n", wantReason: `P[1] (line 1, column 8): duplicate claim key "repo"; same as P[0]`},
		{name: "number element is rejected at the element", src: "[1]\n", wantReason: "P[0] (line 1, column 2): must be a string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.claimKeys(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("claimKeys() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("claimKeys() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("claimKeys() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsClaimKey(t *testing.T) {
	cases := []struct {
		name string
		key  string
		want bool
	}{
		{name: "lower case letters are accepted", key: "repo", want: true},
		{name: "upper case letters, digits, and underscores are accepted", key: "Repo_2", want: true},
		{name: "empty string is rejected", key: "", want: false},
		{name: "hyphen is rejected", key: "a-b", want: false},
		{name: "leading space is rejected", key: " a", want: false},
		{name: "non-ASCII letter is rejected", key: "répo", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isClaimKey(tc.key); got != tc.want {
				t.Errorf("isClaimKey(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

// TestDocumentDeclaration は、各階層で要求するキーの集合 (スキーマ) と、各段階へ渡すパスを確かめる。
// 各段階が持つ規則 (マッピングやシーケンスの形、真偽値、name の形式) は、段階ごとのテストが確かめる。
//
//trace:checks FR-001
func TestDocumentDeclaration(t *testing.T) {
	repositoryDeclaration := func(name string, general General) RepositoryDeclaration {
		return RepositoryDeclaration{
			Reference:    mustReference(t, name),
			DesiredState: DesiredState{General: general},
		}
	}
	first := repositoryDeclaration("owner/repo", General{AllowAutoMerge: new(true)})
	// second は 2 件目の宣言を持つ入力。失敗のケースは 2 件目の宣言を変えて作り、パスの添字を確かめる。
	second := minimal + `  - name: owner/second
    general:
      allow_auto_merge: false
`
	// withWorkflow は、2 件目の宣言に actions.workflow_permissions を足し、その中身を entries にした入力を作る。
	withWorkflow := func(entries string) string {
		return second + "    actions:\n      workflow_permissions:\n" + entries
	}
	actionsOnly := strings.Replace(second, "    general:\n      allow_auto_merge: false\n",
		"    actions:\n      workflow_permissions:\n        default_workflow_permissions: write\n        can_approve_pull_request_reviews: true\n", 1)
	cases := []struct {
		name string
		src  string
		want Declaration
		// wantPath は error の先頭に付く、問題の箇所のパス。パスの直後の " (" まで照合し、前置きや添字の誤りを部分一致で見逃さない。
		wantPath   string
		wantReason string
	}{
		{
			name: "allow_auto_merge alone is read, leaving delete_branch_on_merge omitted",
			src:  minimal,
			want: Declaration{Repositories: []RepositoryDeclaration{first}},
		},
		{
			name: "all repository declarations are read, keeping false as an explicit expected value",
			src:  second,
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				repositoryDeclaration("owner/second", General{AllowAutoMerge: new(false)}),
			}},
		},
		{
			name: "delete_branch_on_merge alone is read, leaving allow_auto_merge omitted",
			src:  strings.Replace(second, "allow_auto_merge: false", "delete_branch_on_merge: true", 1),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				repositoryDeclaration("owner/second", General{DeleteBranchOnMerge: new(true)}),
			}},
		},
		{
			name: "both general settings are read into their own fields",
			src:  strings.Replace(second, "allow_auto_merge: false", "allow_auto_merge: true\n      delete_branch_on_merge: false", 1),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				repositoryDeclaration("owner/second", General{DeleteBranchOnMerge: new(false), AllowAutoMerge: new(true)}),
			}},
		},
		// ルート
		{
			name:       "unknown key at root is rejected",
			src:        minimal + "extra: true\n",
			wantPath:   "root",
			wantReason: `unknown key "extra"`,
		},
		{
			name:       "invalid repositories is rejected at repositories",
			src:        "repositories: []\n",
			wantPath:   "repositories",
			wantReason: "must not be empty",
		},
		{
			name: "default_workflow_permissions alone is read, leaving can_approve_pull_request_reviews omitted",
			src:  withWorkflow("        default_workflow_permissions: read\n"),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						WorkflowPermissions: WorkflowPermissions{DefaultWorkflowPermissions: new(setting.PermissionRead)},
					},
				},
			}},
		},
		{
			name: "can_approve_pull_request_reviews alone is read, leaving default_workflow_permissions omitted",
			src:  withWorkflow("        can_approve_pull_request_reviews: false\n"),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(false)},
					},
				},
			}},
		},
		{
			name: "actions without general is read, leaving every general setting omitted",
			src:  actionsOnly,
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{WorkflowPermissions: WorkflowPermissions{
						DefaultWorkflowPermissions:   new(setting.PermissionWrite),
						CanApprovePullRequestReviews: new(true),
					}},
				},
			}},
		},
		{
			name: "actions with variables alone is read, leaving the Actions permission settings omitted",
			src:  strings.Replace(second, "    general:\n      allow_auto_merge: false\n", "    actions:\n      variables:\n        - name: GO_VERSION\n          value: \"1.27\"\n", 1),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{RepositoryVariables: []VariableDeclaration{
						{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")},
					}},
				},
			}},
		},
		// リポジトリごとの宣言
		{
			name:       "name alone is rejected for lacking both general and actions",
			src:        strings.Replace(second, "    general:\n      allow_auto_merge: false\n", "", 1),
			wantPath:   "repositories[1]",
			wantReason: "must have at least one of general, actions, environments, security, rulesets",
		},
		{
			name:       "missing name is rejected",
			src:        strings.Replace(second, "  - name: owner/second\n", "  -\n", 1),
			wantPath:   "repositories[1]",
			wantReason: `missing key "name"`,
		},
		{
			name:       "non-string name is rejected at the name",
			src:        strings.Replace(second, "owner/second", "42", 1),
			wantPath:   "repositories[1].name",
			wantReason: "must be a string",
		},
		{
			name:       "invalid name is rejected at the name with the value",
			src:        strings.Replace(second, "owner/second", "second", 1),
			wantPath:   "repositories[1].name",
			wantReason: `exactly one "/"; got "second"`,
		},
		{
			name:       "same name as an earlier declaration is rejected at the later declaration",
			src:        strings.Replace(second, "owner/second", "owner/repo", 1),
			wantPath:   "repositories[1]",
			wantReason: `duplicate name "owner/repo"; same as repositories[0]`,
		},
		{
			name:       "name differing only in letter case is rejected as a duplicate",
			src:        strings.Replace(second, "owner/second", "Owner/REPO", 1),
			wantPath:   "repositories[1]",
			wantReason: `duplicate name "Owner/REPO"; same as repositories[0]`,
		},
		// General
		{
			name:       "unknown key in general is rejected",
			src:        second + "      has_discussions: true\n",
			wantPath:   "repositories[1].general",
			wantReason: `unknown key "has_discussions"; expected delete_branch_on_merge, allow_auto_merge, allow_squash_merge, allow_merge_commit, allow_rebase_merge, allow_update_branch`,
		},
		{
			name:       "delete_branch_on_merge without a value is rejected rather than read as omitted",
			src:        second + "      delete_branch_on_merge:\n",
			wantPath:   "repositories[1].general.delete_branch_on_merge",
			wantReason: "must not be null",
		},
		{
			name:       "invalid allow_auto_merge is rejected at allow_auto_merge",
			src:        strings.Replace(second, "allow_auto_merge: false", "allow_auto_merge: FALSE", 1),
			wantPath:   "repositories[1].general.allow_auto_merge",
			wantReason: "must be true or false",
		},
		// Actions
		{
			name: "actions.permissions alone is read into ActionsPermissions, leaving workflow_permissions omitted",
			src:  second + "    actions:\n      permissions:\n        allowed_actions: local_only\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:            General{AllowAutoMerge: new(false)},
						ActionsPermissions: ActionsPermissions{AllowedActions: new(setting.AllowedActionsLocalOnly)},
					},
				},
			}},
		},
		{
			name: "actions.permissions and actions.workflow_permissions are read into their own fields",
			src:  second + "    actions:\n      permissions:\n        allowed_actions: all\n      workflow_permissions:\n        can_approve_pull_request_reviews: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						ActionsPermissions:  ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll)},
						WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(true)},
					},
				},
			}},
		},
		{
			name: "enabled false is read together with actions.workflow_permissions",
			src:  second + "    actions:\n      permissions:\n        enabled: false\n      workflow_permissions:\n        can_approve_pull_request_reviews: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						ActionsPermissions:  ActionsPermissions{Enabled: new(false)},
						WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(true)},
					},
				},
			}},
		},
		{
			name: "access alone is read into the actions access desired state",
			src:  second + "    actions:\n      access:\n        access_level: user\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:       General{AllowAutoMerge: new(false)},
						ActionsAccess: ActionsAccess{AccessLevel: new(setting.AccessUser)},
					},
				},
			}},
		},
		{
			name: "fork_pr_contributor_approval alone is read into the fork pull request approval desired state",
			src:  second + "    actions:\n      fork_pr_contributor_approval:\n        approval_policy: all_external_contributors\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:                 General{AllowAutoMerge: new(false)},
						ForkPullRequestApproval: ForkPullRequestApproval{ApprovalPolicy: new(setting.ForkPullRequestApprovalAllExternalContributors)},
					},
				},
			}},
		},
		{
			name: "artifact_and_log_retention alone is read into the retention desired state",
			src:  second + "    actions:\n      artifact_and_log_retention:\n        days: 30\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:   General{AllowAutoMerge: new(false)},
						Retention: Retention{Days: new(30)},
					},
				},
			}},
		},
		{
			name: "oidc_subject alone is read into the oidc subject desired state",
			src:  second + "    actions:\n      oidc_subject:\n        use_default: false\n        include_claim_keys: [repo, context]\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:     General{AllowAutoMerge: new(false)},
						OIDCSubject: OIDCSubject{Customization: &setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}}},
					},
				},
			}},
		},
		{
			name: "fork_pr_workflows_private_repos alone is read into the private fork pull request workflows desired state",
			src:  second + "    actions:\n      fork_pr_workflows_private_repos:\n        run_workflows_from_fork_pull_requests: true\n        send_write_tokens_to_workflows: false\n        send_secrets_and_variables: false\n        require_approval_for_fork_pr_workflows: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:                         General{AllowAutoMerge: new(false)},
						PrivateForkPullRequestWorkflows: PrivateForkPullRequestWorkflows{Conditions: &setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, RequireApprovalForForkPullRequestWorkflows: true}},
					},
				},
			}},
		},
		{
			name: "fork_pr_contributor_approval and fork_pr_workflows_private_repos together are read into their own desired states",
			src:  second + "    actions:\n      access:\n        access_level: none\n      fork_pr_contributor_approval:\n        approval_policy: first_time_contributors\n      fork_pr_workflows_private_repos:\n        run_workflows_from_fork_pull_requests: true\n        send_write_tokens_to_workflows: false\n        send_secrets_and_variables: false\n        require_approval_for_fork_pr_workflows: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:                         General{AllowAutoMerge: new(false)},
						ActionsAccess:                   ActionsAccess{AccessLevel: new(setting.AccessNone)},
						ForkPullRequestApproval:         ForkPullRequestApproval{ApprovalPolicy: new(setting.ForkPullRequestApprovalFirstTimeContributors)},
						PrivateForkPullRequestWorkflows: PrivateForkPullRequestWorkflows{Conditions: &setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, RequireApprovalForForkPullRequestWorkflows: true}},
					},
				},
			}},
		},
		{
			name:       "unknown key in actions is rejected listing every actions key in order",
			src:        second + "    actions:\n      secrets: {}\n",
			wantPath:   "repositories[1].actions",
			wantReason: `unknown key "secrets"; expected permissions, workflow_permissions, access, fork_pr_contributor_approval, fork_pr_workflows_private_repos, artifact_and_log_retention, oidc_subject, variables`,
		},
		// Environments
		{
			name: "repository with only environments is accepted",
			src:  minimal + "  - name: owner/second\n    environments:\n      - name: staging\n        deployment_branch_policy:\n          mode: protected_branches\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{Environments: []EnvironmentDeclaration{{
						Name:                   mustEnvironmentName(t, "staging"),
						DeploymentBranchPolicy: &setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyProtectedBranches},
					}}},
				},
			}},
		},
		{
			name: "same variable name in two environments and in actions.variables is accepted",
			src: minimal + "  - name: owner/second\n    actions:\n      variables:\n        - name: GO_VERSION\n          value: \"1.27\"\n" +
				"    environments:\n      - name: staging\n        variables:\n          - name: GO_VERSION\n            value: \"1.26\"\n      - name: production\n        variables:\n          - name: GO_VERSION\n            value: \"1.25\"\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						RepositoryVariables: []VariableDeclaration{{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")}},
						Environments: []EnvironmentDeclaration{
							{Name: mustEnvironmentName(t, "staging"), Variables: []VariableDeclaration{{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.26")}}},
							{Name: mustEnvironmentName(t, "production"), Variables: []VariableDeclaration{{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.25")}}},
						},
					},
				},
			}},
		},
		{
			name:       "invalid variable in an environment is rejected at the path of the repository, the environment, and the variable",
			src:        second + "    environments:\n      - name: staging\n        variables:\n          - name: A\n            value: \"\"\n",
			wantPath:   "repositories[1].environments[0].variables[0].value",
			wantReason: "must not be an empty string",
		},
		{
			name:       "invalid environment name is rejected at the path of the repository and the item",
			src:        second + "    environments:\n      - name: staging\n      - name: café\n",
			wantPath:   "repositories[1].environments[1].name",
			wantReason: "must consist of printable ASCII characters",
		},
		// Security
		{
			name: "repository with only security is accepted",
			src:  minimal + "  - name: owner/second\n    security:\n      dependabot_alerts: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference:    mustReference(t, "owner/second"),
					DesiredState: DesiredState{Dependabot: Dependabot{Alerts: new(true)}},
				},
			}},
		},
		{
			name: "repository with only secret scanning settings is accepted",
			src:  minimal + "  - name: owner/second\n    security:\n      secret_scanning_push_protection: false\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference:    mustReference(t, "owner/second"),
					DesiredState: DesiredState{SecretScanning: SecretScanning{PushProtection: new(false)}},
				},
			}},
		},
		{
			name:       "invalid security is rejected at the path of the repository and security",
			src:        second + "    security:\n      dependabot_alerts: false\n      dependabot_security_updates: true\n",
			wantPath:   "repositories[1].security",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		// Rulesets
		{
			name: "repository with only rulesets is accepted",
			src:  minimal + "  - name: owner/second\n    rulesets:\n" + indentLines(rulesetSequence("protect", "release"), "      "),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{Rulesets: []RulesetDeclaration{
						{Name: mustRulesetName(t, "protect"), Desired: setting.RulesetValue(baseRuleset())},
						{Name: mustRulesetName(t, "release"), Desired: setting.RulesetValue(baseRuleset())},
					}},
				},
			}},
		},
		{
			name:       "invalid ruleset is rejected at the path of the repository and the ruleset",
			src:        second + "    rulesets:\n      - name: protect\n",
			wantPath:   "repositories[1].rulesets[0]",
			wantReason: `missing key "target"`,
		},
		// Actions access
		{
			name:       "unknown key in access is rejected",
			src:        second + "    actions:\n      access:\n        access_level: none\n        scope: all\n",
			wantPath:   "repositories[1].actions.access",
			wantReason: `unknown key "scope"; expected access_level`,
		},
		{
			name:       "organization access_level is rejected at actions.access.access_level",
			src:        second + "    actions:\n      access:\n        access_level: organization\n",
			wantPath:   "repositories[1].actions.access.access_level",
			wantReason: "must be none or user",
		},
		// Fork pull requests
		{
			name:       "unknown key in fork_pr_contributor_approval is rejected listing approval_policy",
			src:        second + "    actions:\n      fork_pr_contributor_approval:\n        approval_policy: first_time_contributors\n        days: 30\n",
			wantPath:   "repositories[1].actions.fork_pr_contributor_approval",
			wantReason: `unknown key "days"; expected approval_policy`,
		},
		{
			name:       "invalid fork_pr_workflows_private_repos is rejected at actions.fork_pr_workflows_private_repos",
			src:        second + "    actions:\n      fork_pr_workflows_private_repos:\n        run_workflows_from_fork_pull_requests: true\n",
			wantPath:   "repositories[1].actions.fork_pr_workflows_private_repos",
			wantReason: "missing send_write_tokens_to_workflows",
		},
		{
			name:       "undefined approval_policy is rejected at actions.fork_pr_contributor_approval.approval_policy",
			src:        second + "    actions:\n      fork_pr_contributor_approval:\n        approval_policy: everyone\n",
			wantPath:   "repositories[1].actions.fork_pr_contributor_approval.approval_policy",
			wantReason: `must be first_time_contributors_new_to_github, first_time_contributors, or all_external_contributors; got "everyone"`,
		},
		// Retention
		{
			name:       "invalid days is rejected at actions.artifact_and_log_retention.days",
			src:        second + "    actions:\n      artifact_and_log_retention:\n        days: 0\n",
			wantPath:   "repositories[1].actions.artifact_and_log_retention.days",
			wantReason: "must be a positive integer",
		},
		// OIDC subject
		{
			name:       "invalid use_default is rejected at actions.oidc_subject.use_default",
			src:        second + "    actions:\n      oidc_subject:\n        use_default: yes\n",
			wantPath:   "repositories[1].actions.oidc_subject.use_default",
			wantReason: "must be true or false",
		},
		{
			name:       "empty variables is rejected at actions.variables",
			src:        second + "    actions:\n      variables: []\n",
			wantPath:   "repositories[1].actions.variables",
			wantReason: "must not be empty",
		},
		{
			name:       "invalid permissions is rejected at actions.permissions",
			src:        second + "    actions:\n      permissions:\n        allowed_actions: selected\n",
			wantPath:   "repositories[1].actions.permissions",
			wantReason: "requires selected_actions",
		},
		{
			name:       "empty actions is rejected",
			src:        second + "    actions: {}\n",
			wantPath:   "repositories[1].actions",
			wantReason: "must not be empty",
		},
		{
			name:       "actions without a value is rejected",
			src:        second + "    actions:\n",
			wantPath:   "repositories[1].actions",
			wantReason: "must not be null",
		},
		{
			name:       "duplicate key in actions is rejected",
			src:        withWorkflow("        default_workflow_permissions: read\n      workflow_permissions:\n        default_workflow_permissions: write\n"),
			wantPath:   "repositories[1].actions",
			wantReason: `duplicate key "workflow_permissions"`,
		},
		// Workflow permissions
		{
			name:       "empty workflow_permissions is rejected",
			src:        second + "    actions:\n      workflow_permissions: {}\n",
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: "must not be empty",
		},
		{
			name:       "workflow_permissions without a value is rejected",
			src:        second + "    actions:\n      workflow_permissions:\n",
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: "must not be null",
		},
		{
			name:       "unknown key in workflow_permissions is rejected",
			src:        withWorkflow("        default_workflow_permissions: read\n        sha_pinning_required: true\n"),
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: `unknown key "sha_pinning_required"; expected default_workflow_permissions, can_approve_pull_request_reviews`,
		},
		{
			name:       "duplicate key in workflow_permissions is rejected",
			src:        withWorkflow("        default_workflow_permissions: read\n        default_workflow_permissions: write\n"),
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: `duplicate key "default_workflow_permissions"`,
		},
		{
			name:       "default_workflow_permissions without a value is rejected rather than read as omitted",
			src:        withWorkflow("        default_workflow_permissions:\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.default_workflow_permissions",
			wantReason: "must not be null",
		},
		{
			name:       "undefined default_workflow_permissions is rejected listing read and write",
			src:        withWorkflow("        default_workflow_permissions: admin\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.default_workflow_permissions",
			wantReason: `must be read or write; got "admin"`,
		},
		{
			name:       "can_approve_pull_request_reviews without a value is rejected rather than read as omitted",
			src:        withWorkflow("        can_approve_pull_request_reviews:\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.can_approve_pull_request_reviews",
			wantReason: "must not be null",
		},
		{
			name:       "quoted can_approve_pull_request_reviews is rejected by the same rule as general settings",
			src:        withWorkflow("        can_approve_pull_request_reviews: \"true\"\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.can_approve_pull_request_reviews",
			wantReason: "must be true or false",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeSnippet(t, tc.src).declaration()
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("declaration() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("declaration() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("declaration() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("declaration() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("declaration() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentSquashMergeCommit は、title と message の両方が必須であること、値が定義された文字列に完全一致すること、
// 更新で受け付ける組み合わせだけを受理することと、判定の順序を確かめる。
// 引用符のない PR_TITLE などが YAML で文字列に解決されることも、ここで確かめる。
//
//trace:checks FR-001
func TestDocumentSquashMergeCommit(t *testing.T) {
	const accepts = "GitHub accepts PR_TITLE with PR_BODY, PR_TITLE with BLANK, PR_TITLE with COMMIT_MESSAGES, or COMMIT_OR_PR_TITLE with COMMIT_MESSAGES"
	cases := []struct {
		name       string
		src        string
		want       setting.SquashMergeCommitDefault
		wantPath   string
		wantReason string
	}{
		{name: "PR_TITLE with PR_BODY is read", src: "title: PR_TITLE\nmessage: PR_BODY\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}},
		{name: "PR_TITLE with BLANK is read", src: "title: PR_TITLE\nmessage: BLANK\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank}},
		{name: "PR_TITLE with COMMIT_MESSAGES is read", src: "title: PR_TITLE\nmessage: COMMIT_MESSAGES\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}},
		{name: "COMMIT_OR_PR_TITLE with COMMIT_MESSAGES is read", src: "title: COMMIT_OR_PR_TITLE\nmessage: COMMIT_MESSAGES\n", want: setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}},
		{name: "title alone is rejected naming message", src: "title: PR_TITLE\n", wantPath: "P", wantReason: `missing key "message"`},
		{name: "message alone is rejected naming title", src: "message: PR_BODY\n", wantPath: "P", wantReason: `missing key "title"`},
		{name: "unknown key is rejected showing the accepted keys", src: "title: PR_TITLE\nmessage: PR_BODY\nbody: PR_BODY\n", wantPath: "P", wantReason: `unknown key "body"; expected title, message`},
		{name: "non-string title is rejected at title", src: "title: true\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: "must be a string"},
		{name: "non-string message is rejected at message", src: "title: PR_TITLE\nmessage: 1\n", wantPath: "P.message", wantReason: "must be a string"},
		{name: "undefined title is rejected at title showing the accepted values", src: "title: MERGE_MESSAGE\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: `must be PR_TITLE or COMMIT_OR_PR_TITLE; got "MERGE_MESSAGE"`},
		{name: "undefined message is rejected at message showing the accepted values", src: "title: PR_TITLE\nmessage: PR_TITLE\n", wantPath: "P.message", wantReason: `must be PR_BODY, COMMIT_MESSAGES, or BLANK; got "PR_TITLE"`},
		{
			name:       "COMMIT_OR_PR_TITLE with PR_BODY is rejected at the group listing the accepted combinations",
			src:        "title: COMMIT_OR_PR_TITLE\nmessage: PR_BODY\n",
			wantPath:   "P",
			wantReason: "title COMMIT_OR_PR_TITLE cannot be declared with message PR_BODY; " + accepts,
		},
		{name: "COMMIT_OR_PR_TITLE with BLANK is rejected at the group", src: "title: COMMIT_OR_PR_TITLE\nmessage: BLANK\n", wantPath: "P", wantReason: "title COMMIT_OR_PR_TITLE cannot be declared with message BLANK; " + accepts},
		{name: "undefined title with an unaccepted combination reports the title", src: "title: X\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: `got "X"`},
		{name: "undefined title and undefined message report the title", src: "title: X\nmessage: Y\n", wantPath: "P.title", wantReason: `got "X"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.squashMergeCommit(doc.root, "P")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("squashMergeCommit() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("squashMergeCommit() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("squashMergeCommit() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("squashMergeCommit() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("squashMergeCommit() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentMergeCommit は、merge commit の値の列挙と受け付ける組み合わせが squash merge のものと別であることを確かめる。
//
//trace:checks FR-001
func TestDocumentMergeCommit(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		want       setting.MergeCommitDefault
		wantPath   string
		wantReason string
	}{
		{name: "PR_TITLE with PR_BODY is read", src: "title: PR_TITLE\nmessage: PR_BODY\n", want: setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}},
		{name: "PR_TITLE with BLANK is read", src: "title: PR_TITLE\nmessage: BLANK\n", want: setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessageBlank}},
		{name: "MERGE_MESSAGE with PR_TITLE is read", src: "title: MERGE_MESSAGE\nmessage: PR_TITLE\n", want: setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}},
		{
			name:       "MERGE_MESSAGE with PR_BODY is rejected at the group listing the three accepted combinations",
			src:        "title: MERGE_MESSAGE\nmessage: PR_BODY\n",
			wantPath:   "P",
			wantReason: "title MERGE_MESSAGE cannot be declared with message PR_BODY; GitHub accepts PR_TITLE with PR_BODY, PR_TITLE with BLANK, or MERGE_MESSAGE with PR_TITLE",
		},
		{name: "title alone is rejected naming message", src: "title: PR_TITLE\n", wantPath: "P", wantReason: `missing key "message"`},
		{name: "non-string title is rejected at title", src: "title: true\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: "must be a string"},
		{name: "non-string message is rejected at message", src: "title: PR_TITLE\nmessage: 1\n", wantPath: "P.message", wantReason: "must be a string"},
		{name: "undefined title is rejected at title showing the merge commit values", src: "title: COMMIT_OR_PR_TITLE\nmessage: PR_BODY\n", wantPath: "P.title", wantReason: `must be PR_TITLE or MERGE_MESSAGE; got "COMMIT_OR_PR_TITLE"`},
		{name: "undefined message is rejected at message showing the merge commit values", src: "title: PR_TITLE\nmessage: COMMIT_MESSAGES\n", wantPath: "P.message", wantReason: `must be PR_BODY, PR_TITLE, or BLANK; got "COMMIT_MESSAGES"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.mergeCommit(doc.root, "P")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("mergeCommit() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("mergeCommit() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("mergeCommit() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("mergeCommit() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("mergeCommit() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentGeneral は、general の各設定がそれぞれ独立に宣言できることと、3つのマージ方式をすべて無効にする宣言の拒否、判定の順序を確かめる。
//
//trace:checks FR-001 FR-002
func TestDocumentGeneral(t *testing.T) {
	const allDisabled = "allow_squash_merge, allow_merge_commit, and allow_rebase_merge cannot all be false; GitHub requires at least one merge method"
	cases := []struct {
		name string
		src  string
		want General
		// wantPath は error の先頭に付く、問題の箇所のパス。パスの直後の " (" まで照合する。
		wantPath   string
		wantReason string
	}{
		{name: "delete_branch_on_merge is read into its own field", src: "delete_branch_on_merge: true\n", want: General{DeleteBranchOnMerge: new(true)}},
		{name: "allow_auto_merge is read into its own field", src: "allow_auto_merge: false\n", want: General{AllowAutoMerge: new(false)}},
		{name: "allow_squash_merge is read into its own field", src: "allow_squash_merge: true\n", want: General{AllowSquashMerge: new(true)}},
		{name: "allow_merge_commit is read into its own field", src: "allow_merge_commit: false\n", want: General{AllowMergeCommit: new(false)}},
		{name: "allow_rebase_merge is read into its own field", src: "allow_rebase_merge: true\n", want: General{AllowRebaseMerge: new(true)}},
		{name: "allow_update_branch is read into its own field", src: "allow_update_branch: false\n", want: General{AllowUpdateBranch: new(false)}},
		{name: "has_issues is read into its own field", src: "has_issues: true\n", want: General{HasIssues: new(true)}},
		{name: "has_projects is read into its own field", src: "has_projects: false\n", want: General{HasProjects: new(false)}},
		{name: "has_wiki is read into its own field", src: "has_wiki: true\n", want: General{HasWiki: new(true)}},
		{name: "web_commit_signoff_required is read into its own field", src: "web_commit_signoff_required: false\n", want: General{WebCommitSignoffRequired: new(false)}},
		{name: "description is read into its own field", src: "description: Repository Configurator\n", want: General{Description: new("Repository Configurator")}},
		{name: "description declared empty is read as unset, not as an omission", src: "description: \"\"\n", want: General{Description: new("")}},
		{name: "homepage is read into its own field", src: "homepage: https://example.com\n", want: General{Homepage: new("https://example.com")}},
		{name: "homepage declared empty is read as unset, not as an omission", src: "homepage: ''\n", want: General{Homepage: new("")}},
		{
			name:       "null description is rejected with the empty string as the fix",
			src:        "description: ~\n",
			wantPath:   "P.description",
			wantReason: `must not be null or empty; write "" to leave it unset`,
		},
		{
			name:       "homepage without a value is rejected with the empty string as the fix",
			src:        "homepage:\n",
			wantPath:   "P.homepage",
			wantReason: `must not be null or empty; write "" to leave it unset`,
		},
		{
			name:       "explicitly tagged null description is rejected for its tag without the fix",
			src:        "description: !!null ~\n",
			wantPath:   "P.description",
			wantReason: "explicit tags are not allowed",
		},
		{
			name:       "unquoted number homepage is rejected with the quoted form as the fix",
			src:        "homepage: 2026\n",
			wantPath:   "P.homepage",
			wantReason: `must be a string; got 2026; write "2026" in quotes`,
		},
		{
			name:       "description ending with the newline of a block scalar is rejected as a control character",
			src:        "description: |\n  reco\n",
			wantPath:   "P.description",
			wantReason: "must not contain control characters; found U+000A",
		},
		{
			name:       "whitespace-only description is rejected",
			src:        "description: \" \"\n",
			wantPath:   "P.description",
			wantReason: "must not consist only of whitespace",
		},
		{
			name:       "homepage with an emoji is rejected",
			src:        "homepage: \"https://example.com/\\U0001F600\"\n",
			wantPath:   "P.homepage",
			wantReason: "must not contain characters that take 4 bytes in UTF-8",
		},
		{
			name:       "web_commit_signoff_required error is reported before description error",
			src:        "description: \" \"\nweb_commit_signoff_required: yes\n",
			wantPath:   "P.web_commit_signoff_required",
			wantReason: "must be true or false",
		},
		{
			name:       "description error is reported before homepage error",
			src:        "homepage: 1\ndescription: 1\n",
			wantPath:   "P.description",
			wantReason: "must be a string",
		},
		{name: "topics are read into their own field", src: "topics: [go, cli]\n", want: General{Topics: []string{"go", "cli"}}},
		{
			name:       "homepage error is reported before topics error",
			src:        "topics: [Go]\nhomepage: 1\n",
			wantPath:   "P.homepage",
			wantReason: "must be a string",
		},
		{name: "is_template is read into its own field", src: "is_template: true\n", want: General{IsTemplate: new(true)}},
		{
			name:       "topics error is reported before is_template error",
			src:        "is_template: yes\ntopics: [Go]\n",
			wantPath:   "P.topics[0]",
			wantReason: `write "go"`,
		},
		{
			name:       "is_template error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nis_template: yes\n",
			wantPath:   "P.is_template",
			wantReason: "must be true or false",
		},
		{
			name: "has_pull_requests and pull_request_creation_policy are read into their own fields",
			src:  "has_pull_requests: false\npull_request_creation_policy: collaborators_only\n",
			want: General{HasPullRequests: new(false), PullRequestCreationPolicy: new(setting.PullRequestCreationPolicyCollaboratorsOnly)},
		},
		{
			name:       "undefined pull_request_creation_policy is rejected naming the accepted values",
			src:        "pull_request_creation_policy: members_only\n",
			wantPath:   "P.pull_request_creation_policy",
			wantReason: `must be all or collaborators_only; got "members_only"`,
		},
		{
			name:       "is_template error is reported before has_pull_requests error",
			src:        "has_pull_requests: yes\nis_template: yes\n",
			wantPath:   "P.is_template",
			wantReason: "must be true or false",
		},
		{
			name:       "has_pull_requests error is reported before pull_request_creation_policy error",
			src:        "pull_request_creation_policy: x\nhas_pull_requests: yes\n",
			wantPath:   "P.has_pull_requests",
			wantReason: "must be true or false",
		},
		{
			name:       "pull_request_creation_policy error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\npull_request_creation_policy: x\n",
			wantPath:   "P.pull_request_creation_policy",
			wantReason: `must be all or collaborators_only; got "x"`,
		},
		{
			name:       "topics error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\ntopics: [Go]\n",
			wantPath:   "P.topics[0]",
			wantReason: `write "go"`,
		},
		{
			name:       "homepage error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nhomepage: 1\n",
			wantPath:   "P.homepage",
			wantReason: "must be a string",
		},
		{
			name: "every repository feature declared false is read",
			src:  "has_issues: false\nhas_projects: false\nhas_wiki: false\n",
			want: General{HasIssues: new(false), HasProjects: new(false), HasWiki: new(false)},
		},
		{
			name:       "a setting group error is reported before a repository feature error",
			src:        "has_issues: yes\nsquash_merge_commit:\n  title: X\n  message: PR_BODY\n",
			wantPath:   "P.squash_merge_commit.title",
			wantReason: `got "X"`,
		},
		{
			name:       "has_wiki error is reported before web_commit_signoff_required error",
			src:        "web_commit_signoff_required: yes\nhas_wiki: yes\n",
			wantPath:   "P.has_wiki",
			wantReason: "must be true or false",
		},
		{
			name:       "a repository feature error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nhas_issues: \"true\"\n",
			wantPath:   "P.has_issues",
			wantReason: "must be true or false",
		},
		{
			name:       "every merge method declared false is rejected at general",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\n",
			wantPath:   "P",
			wantReason: allDisabled,
		},
		{
			name:       "allow_update_branch true does not count as a merge method left enabled",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nallow_update_branch: true\n",
			wantPath:   "P",
			wantReason: allDisabled,
		},
		{
			name: "two merge methods false with the third true is read",
			src:  "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: true\n",
			want: General{AllowSquashMerge: new(false), AllowMergeCommit: new(false), AllowRebaseMerge: new(true)},
		},
		{
			name: "two merge methods false with the third omitted is read, leaving the decision to the applicability",
			src:  "allow_squash_merge: false\nallow_rebase_merge: false\n",
			want: General{AllowSquashMerge: new(false), AllowRebaseMerge: new(false)},
		},
		{
			name: "allow_update_branch false does not count as the third merge method",
			src:  "allow_squash_merge: false\nallow_merge_commit: false\nallow_update_branch: false\n",
			want: General{AllowSquashMerge: new(false), AllowMergeCommit: new(false), AllowUpdateBranch: new(false)},
		},
		{
			name:       "quoted merge method is rejected at the value before the combination",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: \"false\"\n",
			wantPath:   "P.allow_rebase_merge",
			wantReason: "must be true or false",
		},
		{
			name: "both setting groups are read into their own fields",
			src:  "squash_merge_commit:\n  title: PR_TITLE\n  message: BLANK\nmerge_commit:\n  title: MERGE_MESSAGE\n  message: PR_TITLE\n",
			want: General{
				SquashMergeCommit: &setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank},
				MergeCommit:       &setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle},
			},
		},
		{
			name: "a setting group alone is a valid general",
			src:  "merge_commit:\n  title: PR_TITLE\n  message: PR_BODY\n",
			want: General{MergeCommit: &setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}},
		},
		{
			name: "allow_squash_merge false with squash_merge_commit is read, leaving the decision to the applicability",
			src:  "allow_squash_merge: false\nsquash_merge_commit:\n  title: PR_TITLE\n  message: PR_BODY\n",
			want: General{
				AllowSquashMerge:  new(false),
				SquashMergeCommit: &setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody},
			},
		},
		{
			name:       "a bool error is reported before a setting group error",
			src:        "squash_merge_commit:\n  title: X\n  message: PR_BODY\nallow_auto_merge: yes\n",
			wantPath:   "P.allow_auto_merge",
			wantReason: "must be true or false",
		},
		{
			name:       "a setting group error is reported before every merge method false",
			src:        "allow_squash_merge: false\nallow_merge_commit: false\nallow_rebase_merge: false\nmerge_commit:\n  title: X\n  message: PR_BODY\n",
			wantPath:   "P.merge_commit.title",
			wantReason: "must be PR_TITLE or MERGE_MESSAGE",
		},
		{
			name:       "squash_merge_commit error is reported before merge_commit error",
			src:        "merge_commit:\n  title: X\n  message: PR_BODY\nsquash_merge_commit:\n  title: Y\n  message: PR_BODY\n",
			wantPath:   "P.squash_merge_commit.title",
			wantReason: `got "Y"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.general(doc.root, "P")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("general() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("general() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("general() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("general() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("general() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentSecurity は、security の各設定がそれぞれ独立に宣言できることと、依存する設定を有効にできない組み合わせの拒否、判定の順序を確かめる。
//
//trace:checks FR-001
func TestDocumentSecurity(t *testing.T) {
	cases := []struct {
		name                              string
		src                               string
		want                              Dependabot
		wantSecretScanning                SecretScanning
		wantPrivateVulnerabilityReporting PrivateVulnerabilityReporting
		wantCodeScanningDefaultSetup      CodeScanningDefaultSetup
		// wantPath は error の先頭に付く、問題の箇所のパス。パスの直後の " (" まで照合する。
		wantPath   string
		wantReason string
	}{
		{name: "dependabot_alerts true alone is read, leaving dependabot_security_updates omitted", src: "dependabot_alerts: true\n", want: Dependabot{Alerts: new(true)}},
		{name: "dependabot_alerts false alone is read, leaving dependabot_security_updates omitted", src: "dependabot_alerts: false\n", want: Dependabot{Alerts: new(false)}},
		{name: "dependabot_security_updates true alone is read, leaving dependabot_alerts omitted", src: "dependabot_security_updates: true\n", want: Dependabot{SecurityUpdates: new(true)}},
		{name: "dependabot_security_updates false alone is read, leaving dependabot_alerts omitted", src: "dependabot_security_updates: false\n", want: Dependabot{SecurityUpdates: new(false)}},
		{name: "alerts true with updates true is read into their own fields", src: "dependabot_alerts: true\ndependabot_security_updates: true\n", want: Dependabot{Alerts: new(true), SecurityUpdates: new(true)}},
		{name: "alerts true with updates false is read into their own fields", src: "dependabot_alerts: true\ndependabot_security_updates: false\n", want: Dependabot{Alerts: new(true), SecurityUpdates: new(false)}},
		{name: "alerts false with updates false is read into their own fields", src: "dependabot_alerts: false\ndependabot_security_updates: false\n", want: Dependabot{Alerts: new(false), SecurityUpdates: new(false)}},
		{
			name:       "alerts false with updates true is rejected at security",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\n",
			wantPath:   "P",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		{name: "empty security is rejected", src: "{}\n", wantPath: "P", wantReason: "must not be empty"},
		{
			name:       "unknown key is rejected",
			src:        "dependabot_alerts: true\nsecret_scanning_validity_checks: true\n",
			wantPath:   "P",
			wantReason: `unknown key "secret_scanning_validity_checks"; expected dependabot_alerts, dependabot_security_updates, secret_scanning, secret_scanning_push_protection, private_vulnerability_reporting, code_scanning_default_setup`,
		},
		{
			name:                         "code_scanning_default_setup alone is read, leaving the other settings omitted",
			src:                          "code_scanning_default_setup:\n  state: not-configured\n",
			wantCodeScanningDefaultSetup: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupNotConfigured)},
		},
		{
			name:                         "code_scanning_default_setup has no combination rule with dependabot",
			src:                          "dependabot_alerts: false\ncode_scanning_default_setup:\n  state: configured\n",
			want:                         Dependabot{Alerts: new(false)},
			wantCodeScanningDefaultSetup: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured)},
		},
		{
			name:       "invalid default setup state is rejected before the dependabot combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\ncode_scanning_default_setup:\n  state: enabled\n",
			wantPath:   "P.code_scanning_default_setup.state",
			wantReason: `must be configured or not-configured; got "enabled"`,
		},
		{
			name:       "not-configured default setup state with query_suite is rejected at the default setup",
			src:        "code_scanning_default_setup:\n  state: not-configured\n  query_suite: default\n",
			wantPath:   "P.code_scanning_default_setup",
			wantReason: "state not-configured cannot be declared with languages, query_suite, or threat_model",
		},
		{
			name:       "invalid query_suite is rejected before the default setup combination",
			src:        "code_scanning_default_setup:\n  state: not-configured\n  query_suite: Extended\n",
			wantPath:   "P.code_scanning_default_setup.query_suite",
			wantReason: `must be default or extended; got "Extended"`,
		},
		{
			name:       "the dependabot combination is rejected before the default setup combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\ncode_scanning_default_setup:\n  state: not-configured\n  languages: [go]\n",
			wantPath:   "P",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		{name: "secret_scanning true alone is read, leaving the push protection omitted", src: "secret_scanning: true\n", wantSecretScanning: SecretScanning{Enabled: new(true)}},
		{name: "secret_scanning false alone is read, leaving the push protection omitted", src: "secret_scanning: false\n", wantSecretScanning: SecretScanning{Enabled: new(false)}},
		{name: "push protection true alone is read, leaving secret_scanning omitted", src: "secret_scanning_push_protection: true\n", wantSecretScanning: SecretScanning{PushProtection: new(true)}},
		{name: "push protection false alone is read, leaving secret_scanning omitted", src: "secret_scanning_push_protection: false\n", wantSecretScanning: SecretScanning{PushProtection: new(false)}},
		{name: "secret_scanning true with push protection true is read into their own fields", src: "secret_scanning: true\nsecret_scanning_push_protection: true\n", wantSecretScanning: SecretScanning{Enabled: new(true), PushProtection: new(true)}},
		{name: "secret_scanning true with push protection false is read into their own fields", src: "secret_scanning: true\nsecret_scanning_push_protection: false\n", wantSecretScanning: SecretScanning{Enabled: new(true), PushProtection: new(false)}},
		{name: "secret_scanning false with push protection false is read into their own fields", src: "secret_scanning: false\nsecret_scanning_push_protection: false\n", wantSecretScanning: SecretScanning{Enabled: new(false), PushProtection: new(false)}},
		{
			name:       "secret_scanning false with push protection true is rejected at security",
			src:        "secret_scanning: false\nsecret_scanning_push_protection: true\n",
			wantPath:   "P",
			wantReason: "secret_scanning false cannot be declared with secret_scanning_push_protection true",
		},
		{
			name:               "dependabot and secret scanning settings are read together",
			src:                "dependabot_alerts: true\nsecret_scanning: true\n",
			want:               Dependabot{Alerts: new(true)},
			wantSecretScanning: SecretScanning{Enabled: new(true)},
		},
		{
			name:       "invalid secret_scanning value is rejected before the dependabot combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\nsecret_scanning: yes\n",
			wantPath:   "P.secret_scanning",
			wantReason: "must be true or false",
		},
		{
			name:       "invalid push protection value is rejected before the secret scanning combination",
			src:        "secret_scanning: false\nsecret_scanning_push_protection: \"true\"\n",
			wantPath:   "P.secret_scanning_push_protection",
			wantReason: "must be true or false",
		},
		{
			name:       "dependabot combination is rejected before the secret scanning combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\nsecret_scanning: false\nsecret_scanning_push_protection: true\n",
			wantPath:   "P",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		{name: "private_vulnerability_reporting true alone is read", src: "private_vulnerability_reporting: true\n", wantPrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(true)}},
		{name: "private_vulnerability_reporting false alone is read", src: "private_vulnerability_reporting: false\n", wantPrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(false)}},
		{
			name:                              "private_vulnerability_reporting has no combination rule with secret_scanning",
			src:                               "secret_scanning: false\nprivate_vulnerability_reporting: true\n",
			wantSecretScanning:                SecretScanning{Enabled: new(false)},
			wantPrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(true)},
		},
		{
			name:       "invalid private_vulnerability_reporting value is rejected before the dependabot combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\nprivate_vulnerability_reporting: yes\n",
			wantPath:   "P.private_vulnerability_reporting",
			wantReason: "must be true or false",
		},
		{
			name:       "quoted dependabot_alerts is rejected at the value before the combination",
			src:        "dependabot_alerts: \"false\"\ndependabot_security_updates: true\n",
			wantPath:   "P.dependabot_alerts",
			wantReason: "must be true or false",
		},
		{
			name:       "quoted dependabot_security_updates is rejected at the value before the combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: \"true\"\n",
			wantPath:   "P.dependabot_security_updates",
			wantReason: "must be true or false",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			var desired DesiredState
			err := doc.security(doc.root, "P", &desired)
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("security() = %+v, want error", desired)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("security() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("security() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("security() error = %v", err)
			}
			if !reflect.DeepEqual(desired.Dependabot, tc.want) {
				t.Errorf("security() Dependabot = %+v, want %+v", desired.Dependabot, tc.want)
			}
			if !reflect.DeepEqual(desired.SecretScanning, tc.wantSecretScanning) {
				t.Errorf("security() SecretScanning = %+v, want %+v", desired.SecretScanning, tc.wantSecretScanning)
			}
			if !reflect.DeepEqual(desired.PrivateVulnerabilityReporting, tc.wantPrivateVulnerabilityReporting) {
				t.Errorf("security() PrivateVulnerabilityReporting = %+v, want %+v", desired.PrivateVulnerabilityReporting, tc.wantPrivateVulnerabilityReporting)
			}
			if !reflect.DeepEqual(desired.CodeScanningDefaultSetup, tc.wantCodeScanningDefaultSetup) {
				t.Errorf("security() CodeScanningDefaultSetup = %+v, want %+v", desired.CodeScanningDefaultSetup, tc.wantCodeScanningDefaultSetup)
			}
		})
	}
}

// TestDocumentCodeScanningDefaultSetup は、code_scanning_default_setup が4つのキーをどれも省略できるキーとして受け付けることを確かめる (YAML 設定仕様の Security)。
//
//trace:checks FR-001
func TestDocumentCodeScanningDefaultSetup(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		want       CodeScanningDefaultSetup
		wantPath   string
		wantReason string
	}{
		{name: "state alone is read", src: "state: configured\n", want: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured)}},
		{name: "languages alone are read in the declared order", src: "languages: [go, actions]\n", want: CodeScanningDefaultSetup{Languages: []string{"go", "actions"}}},
		{name: "query_suite alone is read", src: "query_suite: extended\n", want: CodeScanningDefaultSetup{QuerySuite: new(setting.CodeScanningQuerySuiteExtended)}},
		{name: "threat_model alone is read", src: "threat_model: remote_and_local\n", want: CodeScanningDefaultSetup{ThreatModel: new(setting.CodeScanningThreatModelRemoteAndLocal)}},
		{
			name: "configured state with the three settings is read",
			src:  "state: configured\nlanguages: [go]\nquery_suite: default\nthreat_model: remote\n",
			want: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured), Languages: []string{"go"}, QuerySuite: new(setting.CodeScanningQuerySuiteDefault), ThreatModel: new(setting.CodeScanningThreatModelRemote)},
		},
		{name: "empty languages are rejected", src: "state: configured\nlanguages: []\n", wantPath: "P.languages", wantReason: "must not be empty"},
		{name: "invalid threat_model is rejected at its key", src: "threat_model: local\n", wantPath: "P.threat_model", wantReason: `must be remote or remote_and_local; got "local"`},
		{name: "unknown key is rejected listing the four keys", src: "runner_type: standard\n", wantReason: `unknown key "runner_type"; expected state, languages, query_suite, threat_model`},
		{name: "empty mapping is rejected", src: "{}\n", wantReason: "must not be empty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.codeScanningDefaultSetup(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("codeScanningDefaultSetup() error = %v, want it to contain %q", err, tc.wantReason)
				}
				if tc.wantPath != "" && (err == nil || !strings.HasPrefix(err.Error(), tc.wantPath+" (")) {
					t.Errorf("codeScanningDefaultSetup() error = %v, want it to start with %q", err, tc.wantPath+" (")
				}
				return
			}
			if err != nil {
				t.Fatalf("codeScanningDefaultSetup() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("codeScanningDefaultSetup() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDeclaresSettingsUnderNotConfiguredState は、state: not-configured と3設定のどれかの組だけを拒否の対象とする規則を確かめる。
// 拒否されないケースは、拒否される宣言の条件を 1 つだけ変えて作る。
func TestDeclaresSettingsUnderNotConfiguredState(t *testing.T) {
	notConfigured, configured := setting.CodeScanningDefaultSetupNotConfigured, setting.CodeScanningDefaultSetupConfigured
	cases := []struct {
		name  string
		setup CodeScanningDefaultSetup
		want  bool
	}{
		{name: "not-configured with languages is rejected", setup: CodeScanningDefaultSetup{State: &notConfigured, Languages: []string{"go"}}, want: true},
		{name: "not-configured with query_suite is rejected", setup: CodeScanningDefaultSetup{State: &notConfigured, QuerySuite: new(setting.CodeScanningQuerySuiteDefault)}, want: true},
		{name: "not-configured with threat_model is rejected", setup: CodeScanningDefaultSetup{State: &notConfigured, ThreatModel: new(setting.CodeScanningThreatModelRemote)}, want: true},
		{name: "not-configured alone is accepted", setup: CodeScanningDefaultSetup{State: &notConfigured}, want: false},
		{name: "configured with the three settings is accepted", setup: CodeScanningDefaultSetup{State: &configured, Languages: []string{"go"}, QuerySuite: new(setting.CodeScanningQuerySuiteDefault), ThreatModel: new(setting.CodeScanningThreatModelRemote)}, want: false},
		{name: "the three settings without state are accepted", setup: CodeScanningDefaultSetup{Languages: []string{"go"}}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := declaresSettingsUnderNotConfiguredState(tc.setup); got != tc.want {
				t.Errorf("declaresSettingsUnderNotConfiguredState(%+v) = %t, want %t", tc.setup, got, tc.want)
			}
		})
	}
}

// TestDisablesPrerequisiteOfEnabled は、前提の設定を false、依存する設定を有効と宣言した組だけを拒否の対象とする規則を確かめる。
// 拒否されないケースは、拒否される宣言 (前提の設定が false、依存する設定が true) の条件を 1 つだけ変えて作る。
func TestDisablesPrerequisiteOfEnabled(t *testing.T) {
	on, off := true, false
	dependabot := setting.Dependencies()[0]
	secretScanning := setting.Dependencies()[1]
	cases := []struct {
		name       string
		desired    DesiredState
		dependency setting.Dependency
		want       bool
	}{
		{name: "disabled alerts with enabled security updates is rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &off, SecurityUpdates: &on}}, dependency: dependabot, want: true},
		{name: "disabled secret scanning with enabled push protection is rejected", desired: DesiredState{SecretScanning: SecretScanning{Enabled: &off, PushProtection: &on}}, dependency: secretScanning, want: true},
		{name: "omitted prerequisite is not rejected", desired: DesiredState{Dependabot: Dependabot{SecurityUpdates: &on}}, dependency: dependabot},
		{name: "enabled prerequisite is not rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &on, SecurityUpdates: &on}}, dependency: dependabot},
		{name: "omitted dependent is not rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &off}}, dependency: dependabot},
		{name: "disabled dependent is not rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &off, SecurityUpdates: &off}}, dependency: dependabot},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := disablesPrerequisiteOfEnabled(tc.desired, tc.dependency); got != tc.want {
				t.Errorf("disablesPrerequisiteOfEnabled() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestDocumentEnvironments は、environments の並びが持つ規則 (空の拒否、同一とみなす名前の重複、宣言の並びの保持) を確かめる。
// 拒否のケースは、受理される入力 (base) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentEnvironments(t *testing.T) {
	const base = "- name: staging\n- name: production\n"
	declaration := func(name string) EnvironmentDeclaration {
		return EnvironmentDeclaration{Name: mustEnvironmentName(t, name)}
	}
	cases := []struct {
		name       string
		src        string
		want       []EnvironmentDeclaration
		wantPath   string
		wantReason string
	}{
		{name: "declarations are read in the declared order, not sorted by name", src: base, want: []EnvironmentDeclaration{declaration("staging"), declaration("production")}},
		{name: "names differing in more than letter case are both accepted", src: "- name: staging\n- name: staging2\n", want: []EnvironmentDeclaration{declaration("staging"), declaration("staging2")}},
		{name: "empty sequence is rejected", src: "[]\n", wantPath: "E", wantReason: "must not be empty"},
		{name: "same name as an earlier declaration is rejected at the later declaration", src: base + "- name: staging\n", wantPath: "E[2]", wantReason: `duplicate name "staging"; same as E[0] (compared ignoring letter case)`},
		{name: "name differing only in letter case is rejected as a duplicate naming the earlier index", src: base + "- name: PRODUCTION\n", wantPath: "E[2]", wantReason: `duplicate name "PRODUCTION"; same as E[1] (compared ignoring letter case)`},
		{name: "invalid item is rejected at the item", src: "- name: staging\n- deployment_branch_policy:\n    mode: all\n", wantPath: "E[1]", wantReason: `missing key "name"`},
		{name: "declaration of absence is read in the declared order beside an existing environment", src: "- name: staging\n- name: production\n  state: absent\n", want: []EnvironmentDeclaration{declaration("staging"), {Name: mustEnvironmentName(t, "production"), DeclaredAbsent: true}}},
		{name: "declaration of absence differing only in letter case from an earlier existence is rejected as a duplicate", src: "- name: staging\n- name: STAGING\n  state: absent\n", wantPath: "E[1]", wantReason: `duplicate name "STAGING"; same as E[0] (compared ignoring letter case)`},
		{name: "existence differing only in letter case from an earlier declaration of absence is rejected as a duplicate", src: "- name: staging\n  state: absent\n- name: STAGING\n", wantPath: "E[1]", wantReason: `duplicate name "STAGING"; same as E[0] (compared ignoring letter case)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.environments(doc.root, "E")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("environments() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("environments() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("environments() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("environments() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("environments() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-001
func TestDocumentVariables(t *testing.T) {
	const base = "- name: GO_VERSION\n  value: \"1.27\"\n- name: GO_ARCH\n  value: amd64\n"
	cases := []struct {
		name       string
		src        string
		want       []VariableDeclaration
		wantPath   string
		wantReason string
	}{
		{
			name: "declarations are read in the declared order, not sorted by name",
			src:  base,
			want: []VariableDeclaration{
				{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")},
				{Name: mustVariableName(t, "GO_ARCH"), Desired: setting.VariableValue("amd64")},
			},
		},
		{
			name: "declaration of absence is read in the declared order beside a value",
			src:  "- name: GO_VERSION\n  value: \"1.27\"\n- name: GO_ARCH\n  state: absent\n",
			want: []VariableDeclaration{
				{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")},
				{Name: mustVariableName(t, "GO_ARCH"), Desired: setting.Absent()},
			},
		},
		{name: "absence after a value of the same name is rejected at the later declaration", src: base + "- name: GO_VERSION\n  state: absent\n", wantPath: "V[2]", wantReason: `duplicate name "GO_VERSION"; same as V[0]`},
		{name: "empty sequence is rejected", src: "[]\n", wantPath: "V", wantReason: "must not be empty"},
		{name: "same name as an earlier declaration is rejected at the later declaration", src: base + "- name: GO_VERSION\n  value: \"1.28\"\n", wantPath: "V[2]", wantReason: `duplicate name "GO_VERSION"; same as V[0]`},
		{name: "invalid item is rejected at the item", src: "- name: GO_VERSION\n  value: \"1.27\"\n- name: GO_ARCH\n", wantPath: "V[1]", wantReason: `missing key "value"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.variables(doc.root, "V")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("variables() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("variables() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("variables() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("variables() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("variables() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentVariable は、一つの変数の宣言が持つ規則 (キーの集合、name の形式、value の空文字列) を確かめる。
// 拒否のケースは、受理される入力 (base) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentVariable(t *testing.T) {
	const base = "name: GO_VERSION\nvalue: \"1.27\"\n"
	cases := []struct {
		name       string
		src        string
		want       VariableDeclaration
		wantPath   string
		wantReason string
	}{
		{name: "name and value are read into the declaration", src: base, want: VariableDeclaration{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")}},
		{name: "value of spaces is read without trimming", src: strings.Replace(base, `"1.27"`, `" "`, 1), want: VariableDeclaration{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue(" ")}},
		{name: "empty string value is rejected", src: strings.Replace(base, `"1.27"`, `""`, 1), wantPath: "V.value", wantReason: "must not be an empty string"},
		{name: "missing name is rejected", src: "value: \"1.27\"\n", wantPath: "V", wantReason: `missing key "name"`},
		{name: "missing value is rejected", src: "name: GO_VERSION\n", wantPath: "V", wantReason: `missing key "value"`},
		{name: "plain scalar state absent without value is read as the declaration of absence", src: "name: GO_VERSION\nstate: absent\n", want: VariableDeclaration{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.Absent()}},
		{name: "state absent with a value is rejected at the value", src: base + "state: absent\n", wantPath: "V.value", wantReason: `value is not allowed when state is "absent"`},
		{name: "state absent with a null value is rejected at the value with the same reason", src: "name: GO_VERSION\nstate: absent\nvalue: ~\n", wantPath: "V.value", wantReason: `value is not allowed when state is "absent"`},
		{name: "state absent with an empty string value is rejected at the value with the same reason", src: "name: GO_VERSION\nstate: absent\nvalue: \"\"\n", wantPath: "V.value", wantReason: `value is not allowed when state is "absent"`},
		{name: "state present is rejected at the state", src: "name: GO_VERSION\nstate: present\n", wantPath: "V.state", wantReason: `must be absent; got "present"`},
		{name: "state present with a value is rejected at the state, before the combination", src: base + "state: present\n", wantPath: "V.state", wantReason: `must be absent; got "present"`},
		{name: "name against the naming rule with state absent is rejected at the name", src: "name: go_version\nstate: absent\n", wantPath: "V.name", wantReason: `must be upper case; write "GO_VERSION"; got "go_version"`},
		{name: "null value without state is rejected and does not declare absence", src: "name: GO_VERSION\nvalue: ~\n", wantPath: "V.value", wantReason: "must not be null or empty"},
		{name: "unknown key lists name, value, and state", src: base + "labels: x\n", wantPath: "V", wantReason: `unknown key "labels"; expected name, value, state`},
		{name: "name against the naming rule is rejected at the name", src: strings.Replace(base, "GO_VERSION", "go_version", 1), wantPath: "V.name", wantReason: `must be upper case; write "GO_VERSION"; got "go_version"`},
		{name: "unquoted boolean name is rejected as not a string without a quoting hint", src: strings.Replace(base, "GO_VERSION", "TRUE", 1), wantPath: "V.name", wantReason: "must be a string"},
		{name: "unquoted number value is rejected with a quoting hint", src: strings.Replace(base, `"1.27"`, "1.27", 1), wantPath: "V.value", wantReason: `must be a string; got 1.27; write "1.27" in quotes`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.variable(doc.root, "V")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("variable() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("variable() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				// 理由の後ろに直し方が続かないことも確かめるため、末尾で比べる
				if !strings.HasSuffix(err.Error(), tc.wantReason) {
					t.Errorf("variable() error = %q, want it to end with %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("variable() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("variable() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentEnvironment は、一つの Environment の宣言が持つ規則 (name の形式、キーの集合、デプロイ元制限の省略) を確かめる。
// 拒否のケースは、受理される入力 (base) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentEnvironment(t *testing.T) {
	const base = "name: staging\ndeployment_branch_policy:\n  mode: all\n"
	cases := []struct {
		name       string
		src        string
		want       EnvironmentDeclaration
		wantPath   string
		wantReason string
	}{
		{
			name: "name with deployment_branch_policy is read into both fields",
			src:  base,
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), DeploymentBranchPolicy: &setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyAll}},
		},
		{
			name: "name alone is read, leaving deployment_branch_policy omitted",
			src:  "name: staging\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging")},
		},
		{name: "missing name is rejected", src: "deployment_branch_policy:\n  mode: all\n", wantPath: "E", wantReason: `missing key "name"`},
		{name: "non-string name is rejected", src: strings.Replace(base, "staging", "42", 1), wantPath: "E.name", wantReason: "must be a string"},
		{name: "non-ASCII name is rejected at the name", src: strings.Replace(base, "staging", "café", 1), wantPath: "E.name", wantReason: `must consist of printable ASCII characters; got "café"`},
		{name: "unknown key is rejected", src: base + "labels: {}\n", wantPath: "E", wantReason: `unknown key "labels"; expected name, deployment_branch_policy, reviewers, prevent_self_review, wait_timer, variables, state`},
		{
			name: "prevent_self_review and wait_timer are read into pointers",
			src:  "name: staging\nprevent_self_review: true\nwait_timer: 30\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), PreventSelfReview: new(true), WaitTimer: new(30)},
		},
		{
			name: "prevent_self_review false is read as a non-nil false",
			src:  "name: staging\nprevent_self_review: false\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), PreventSelfReview: new(false)},
		},
		{
			name: "wait_timer 0 is accepted as the lower bound",
			src:  "name: staging\nwait_timer: 0\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), WaitTimer: new(0)},
		},
		{
			name: "wait_timer 43199 is accepted as the upper bound",
			src:  "name: staging\nwait_timer: 43199\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), WaitTimer: new(43199)},
		},
		{name: "wait_timer 43200 is rejected", src: "name: staging\nwait_timer: 43200\n", wantPath: "E.wait_timer", wantReason: "must be an integer from 0 to 43199; got 43200"},
		{name: "negative wait_timer is rejected", src: "name: staging\nwait_timer: -1\n", wantPath: "E.wait_timer", wantReason: `must be an integer; got "-1"`},
		{name: "float wait_timer is rejected", src: "name: staging\nwait_timer: 2.0\n", wantPath: "E.wait_timer", wantReason: `must be an integer; got "2.0"`},
		{name: "string wait_timer is rejected", src: "name: staging\nwait_timer: \"30\"\n", wantPath: "E.wait_timer", wantReason: `must be an integer; got "30"`},
		{name: "True prevent_self_review is rejected", src: "name: staging\nprevent_self_review: True\n", wantPath: "E.prevent_self_review", wantReason: "must be true or false"},
		{
			name:       "empty reviewers with prevent_self_review true is rejected at prevent_self_review",
			src:        "name: staging\nreviewers: []\nprevent_self_review: true\n",
			wantPath:   "E.prevent_self_review",
			wantReason: "must not be true when reviewers is []; GitHub keeps prevent_self_review only while the environment has reviewers",
		},
		{
			name: "empty reviewers with prevent_self_review false is accepted",
			src:  "name: staging\nreviewers: []\nprevent_self_review: false\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), ReviewerSet: new(setting.ReviewerSetOf(nil)), PreventSelfReview: new(false)},
		},
		{
			name: "omitted reviewers with prevent_self_review true is accepted",
			src:  "name: staging\nprevent_self_review: true\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), PreventSelfReview: new(true)},
		},
		{
			name: "one reviewer with prevent_self_review true is accepted",
			src:  "name: staging\nreviewers:\n  - type: User\n    id: 1\nprevent_self_review: true\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), ReviewerSet: new(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), PreventSelfReview: new(true)},
		},
		{
			name:       "invalid wait_timer is reported before the reviewers combination",
			src:        "name: staging\nreviewers: []\nprevent_self_review: true\nwait_timer: -1\n",
			wantPath:   "E.wait_timer",
			wantReason: `must be an integer; got "-1"`,
		},
		{
			name: "reviewers is read into a non-nil set in the declared order",
			src:  "name: staging\nreviewers:\n  - type: User\n    id: 2\n  - type: User\n    id: 1\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), ReviewerSet: new(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 2}, {Type: setting.ReviewerUser, ID: 1}}))},
		},
		{
			name: "empty reviewers is read as a non-nil empty set",
			src:  "name: staging\nreviewers: []\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), ReviewerSet: new(setting.ReviewerSetOf(nil))},
		},
		{name: "invalid reviewers is rejected at reviewers", src: "name: staging\nreviewers:\n  - type: User\n    id: 0\n", wantPath: "E.reviewers[0].id", wantReason: "must be a positive integer; got 0"},
		{
			name: "variables are read in the declared order into Variables",
			src:  "name: staging\nvariables:\n  - name: GO_VERSION\n    value: \"1.27\"\n  - name: GO_ARCH\n    value: amd64\n",
			want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), Variables: []VariableDeclaration{
				{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")},
				{Name: mustVariableName(t, "GO_ARCH"), Desired: setting.VariableValue("amd64")},
			}},
		},
		{name: "duplicate variable name is rejected at the later variable", src: "name: staging\nvariables:\n  - name: A\n    value: x\n  - name: A\n    value: y\n", wantPath: "E.variables[1]", wantReason: `duplicate name "A"`},
		{name: "variables without name is rejected for the missing name", src: "variables:\n  - name: A\n    value: x\n", wantPath: "E", wantReason: `missing key "name"`},
		{name: "invalid deployment_branch_policy is rejected at deployment_branch_policy", src: strings.Replace(base, "mode: all", "mode: custom", 1), wantPath: "E.deployment_branch_policy.mode", wantReason: "must be all, protected_branches, or selected"},
		{name: "name with state absent is read as the declaration of absence", src: "name: staging\nstate: absent\n", want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging"), DeclaredAbsent: true}},
		{name: "name without state is not the declaration of absence", src: "name: staging\n", want: EnvironmentDeclaration{Name: mustEnvironmentName(t, "staging")}},
		{name: "deployment_branch_policy with state absent is rejected at the key", src: base + "state: absent\n", wantPath: "E.deployment_branch_policy", wantReason: `deployment_branch_policy is not allowed when state is "absent"`},
		{name: "reviewers with state absent is rejected at the key", src: "name: staging\nreviewers: []\nstate: absent\n", wantPath: "E.reviewers", wantReason: `reviewers is not allowed when state is "absent"`},
		{name: "prevent_self_review with state absent is rejected at the key", src: "name: staging\nprevent_self_review: false\nstate: absent\n", wantPath: "E.prevent_self_review", wantReason: `prevent_self_review is not allowed when state is "absent"`},
		{name: "wait_timer with state absent is rejected at the key", src: "name: staging\nwait_timer: 0\nstate: absent\n", wantPath: "E.wait_timer", wantReason: `wait_timer is not allowed when state is "absent"`},
		{name: "variables with state absent is rejected at the key", src: "name: staging\nvariables:\n  - name: A\n    value: x\nstate: absent\n", wantPath: "E.variables", wantReason: `variables is not allowed when state is "absent"`},
		{name: "two keys with state absent show the earlier key in the fixed order, not the declared order", src: "name: staging\nwait_timer: 0\nreviewers: []\nstate: absent\n", wantPath: "E.reviewers", wantReason: `reviewers is not allowed when state is "absent"`},
		{name: "variables of absent variables only with state absent is rejected at variables", src: "name: staging\nvariables:\n  - name: A\n    state: absent\nstate: absent\n", wantPath: "E.variables", wantReason: `variables is not allowed when state is "absent"`},
		{name: "invalid state with wait_timer is rejected at the state before the combination", src: "name: staging\nwait_timer: 0\nstate: present\n", wantPath: "E.state", wantReason: `must be absent; got "present"`},
		{name: "state absent with invalid wait_timer is rejected as the combination before the content", src: "name: staging\nwait_timer: -1\nstate: absent\n", wantPath: "E.wait_timer", wantReason: `wait_timer is not allowed when state is "absent"`},
		{name: "invalid name with state absent is rejected at the name", src: "name: café\nstate: absent\n", wantPath: "E.name", wantReason: `must consist of printable ASCII characters; got "café"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.environment(doc.root, "E")
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("environment() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("environment() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("environment() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("environment() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("environment() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentDeploymentBranchPolicy は、デプロイ元制限の宣言の方式と patterns の組み合わせを確かめる。
//
//trace:checks FR-001
func TestDocumentDeploymentBranchPolicy(t *testing.T) {
	const base = "mode: selected\npatterns:\n  - type: branch\n    name: main\n"
	main := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	cases := []struct {
		name       string
		src        string
		want       setting.DeploymentBranchPolicy
		wantReason string
	}{
		{name: "all is read without patterns", src: "mode: all\n", want: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyAll}},
		{name: "protected_branches is read without patterns", src: "mode: protected_branches\n", want: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyProtectedBranches}},
		{name: "selected with patterns is read into mode and patterns", src: base, want: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicySelected, Patterns: []setting.DeploymentPattern{main}}},
		{name: "selected with empty patterns is read as an empty set", src: "mode: selected\npatterns: []\n", want: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicySelected, Patterns: []setting.DeploymentPattern{}}},
		{name: "selected without patterns is rejected at the policy", src: "mode: selected\n", wantReason: `P (line 1, column 1): mode "selected" requires patterns`},
		{name: "selected with null patterns is rejected", src: "mode: selected\npatterns:\n", wantReason: "P.patterns (line 2, column 10): must not be null or empty"},
		{name: "all with patterns is rejected at patterns", src: "mode: all\npatterns:\n  - type: branch\n    name: main\n", wantReason: `P.patterns (line 3, column 3): patterns is allowed only when mode is "selected"; got mode "all"`},
		{name: "protected_branches with empty patterns is rejected at patterns", src: "mode: protected_branches\npatterns: []\n", wantReason: `P.patterns (line 2, column 11): patterns is allowed only when mode is "selected"; got mode "protected_branches"`},
		{name: "all with invalid patterns is rejected by the combination", src: "mode: all\npatterns:\n  - main\n", wantReason: `patterns is allowed only when mode is "selected"`},
		{name: "unknown mode with patterns is rejected at the mode", src: "mode: custom\npatterns: []\n", wantReason: `P.mode (line 1, column 7): must be all, protected_branches, or selected; got "custom"`},
		{name: "non-string mode is rejected", src: "mode: 1\n", wantReason: "P.mode (line 1, column 7): must be a string"},
		{name: "only patterns is rejected for the missing mode", src: "patterns: []\n", wantReason: `missing key "mode"`},
		{name: "unknown key is rejected", src: base + "id: 1\n", wantReason: `unknown key "id"; expected mode, patterns`},
		{name: "empty mapping is rejected", src: "{}\n", wantReason: "must not be empty"},
		{name: "invalid pattern is reported at its path", src: "mode: selected\npatterns:\n  - type: Branch\n    name: main\n", wantReason: "P.patterns[0].type (line 3, column 11): must be branch or tag"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.deploymentBranchPolicy(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("deploymentBranchPolicy() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("deploymentBranchPolicy() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("deploymentBranchPolicy() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentDeploymentPatterns は、個別パターンの一覧の並び、空集合、重複の判定を確かめる。
//
//trace:checks FR-001
func TestDocumentDeploymentPatterns(t *testing.T) {
	branch := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: name}
	}
	tag := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: name}
	}
	cases := []struct {
		name       string
		src        string
		want       []setting.DeploymentPattern
		wantReason string
	}{
		{name: "two patterns are read in declaration order", src: "- {type: branch, name: release/*}\n- {type: tag, name: main}\n", want: []setting.DeploymentPattern{branch("release/*"), tag("main")}},
		{name: "empty sequence is read as no patterns", src: "[]\n", want: []setting.DeploymentPattern{}},
		{name: "non-sequence is rejected", src: "type: branch\n", wantReason: "S (line 1, column 1): must be a sequence"},
		{name: "duplicate pair is rejected at the later element", src: "- {type: branch, name: main}\n- {type: branch, name: main}\n", wantReason: `S[1] (line 2, column 3): duplicate pattern branch "main"; same as S[0]`},
		{name: "same name with different type is accepted", src: "- {type: branch, name: main}\n- {type: tag, name: main}\n", want: []setting.DeploymentPattern{branch("main"), tag("main")}},
		{name: "names differing only in letter case are accepted", src: "- {type: branch, name: main}\n- {type: branch, name: MAIN}\n", want: []setting.DeploymentPattern{branch("main"), branch("MAIN")}},
		{name: "escaped spelling of the same name is a duplicate", src: "- {type: branch, name: main}\n- {type: branch, name: \"\\x6dain\"}\n", wantReason: `S[1] (line 2, column 3): duplicate pattern branch "main"; same as S[0]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.deploymentPatterns(doc.root, "S")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("deploymentPatterns() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("deploymentPatterns() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("deploymentPatterns() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentDeploymentPattern は、個別パターン 1 件の type と name の規則を確かめる。
// 拒否のケースは、受理される入力 (base) の条件を 1 つだけ変えて作る。
//
//trace:checks FR-001
func TestDocumentDeploymentPattern(t *testing.T) {
	const base = "type: branch\nname: main\n"
	cases := []struct {
		name       string
		src        string
		want       setting.DeploymentPattern
		wantReason string
	}{
		{name: "branch is read", src: base, want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}},
		{name: "tag is read", src: "type: tag\nname: main\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "main"}},
		{name: "missing type is rejected without defaulting to branch", src: "name: main\n", wantReason: `missing key "type"`},
		{name: "missing name is rejected", src: "type: branch\n", wantReason: `missing key "name"`},
		{name: "type with different letter case is rejected", src: "type: Branch\nname: main\n", wantReason: `P.type (line 1, column 7): must be branch or tag; got "Branch"`},
		{name: "non-string type is rejected", src: "type: 1\nname: main\n", wantReason: "P.type (line 1, column 7): must be a string"},
		{name: "empty name is rejected", src: "type: branch\nname: \"\"\n", wantReason: `P.name (line 2, column 7): must not be empty or have leading or trailing whitespace; got ""`},
		{name: "name with leading space is rejected", src: "type: branch\nname: \" main\"\n", wantReason: `must not be empty or have leading or trailing whitespace; got " main"`},
		{name: "name with trailing space is rejected", src: "type: branch\nname: \"main \"\n", wantReason: `must not be empty or have leading or trailing whitespace; got "main "`},
		{name: "name surrounded by no-break spaces is rejected", src: "type: branch\nname: \"\\u00a0main\\u00a0\"\n", wantReason: "must not be empty or have leading or trailing whitespace"},
		{name: "name with inner space is rejected", src: "type: branch\nname: \"rel ease\"\n", wantReason: `P.name (line 2, column 7): must not contain ASCII spaces or C0 control characters; got "rel ease"`},
		{name: "name with inner control character is rejected", src: "type: branch\nname: \"rel\\x1fease\"\n", wantReason: "must not contain ASCII spaces or C0 control characters"},
		{name: "name with inner no-break space is read as written", src: "type: branch\nname: \"rel\\u00a0ease\"\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "rel\u00a0ease"}},
		{name: "name with exclamation mark and DEL is read as written", src: "type: branch\nname: \"rel!\\x7fease\"\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "rel!\x7fease"}},
		{name: "non-string name is rejected", src: "type: branch\nname: 1.0\n", wantReason: "P.name (line 2, column 7): must be a string"},
		{name: "unknown key is rejected", src: base + "id: 1\n", wantReason: `unknown key "id"; expected type, name`},
		{name: "non-mapping element is rejected", src: "main\n", wantReason: "P (line 1, column 1): must be a mapping"},
		{name: "name is read as written", src: "type: branch\nname: Release/v*.*\n", want: setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "Release/v*.*"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.deploymentPattern(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("deploymentPattern() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("deploymentPattern() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("deploymentPattern() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentReviewerSet は、担当者の集合の宣言の件数、並び、重複、誤りを示す順を確かめる。
//
//trace:checks FR-001
func TestDocumentReviewerSet(t *testing.T) {
	user := func(id int64) setting.Reviewer { return setting.Reviewer{Type: setting.ReviewerUser, ID: id} }
	const sixUsers = "- {type: User, id: 1}\n- {type: User, id: 2}\n- {type: User, id: 3}\n- {type: User, id: 4}\n- {type: User, id: 5}\n- {type: User, id: 6}\n"
	cases := []struct {
		name       string
		src        string
		want       []setting.Reviewer
		wantReason string
	}{
		{name: "empty sequence is read as an empty set", src: "[]\n", want: []setting.Reviewer{}},
		{name: "six reviewers are accepted", src: sixUsers, want: []setting.Reviewer{user(1), user(2), user(3), user(4), user(5), user(6)}},
		{name: "reviewers are read in declaration order", src: "- {type: User, id: 9}\n- {type: User, id: 3}\n", want: []setting.Reviewer{user(9), user(3)}},
		{name: "seven reviewers are rejected at the sequence", src: sixUsers + "- {type: User, id: 7}\n", wantReason: "S (line 1, column 1): must have at most 6 reviewers; got 7"},
		{name: "seven reviewers with an invalid first element report the count first", src: "- {type: Team, id: 0}\n" + sixUsers, wantReason: "S (line 1, column 1): must have at most 6 reviewers; got 7"},
		{name: "duplicate pair is rejected at the later element", src: "- {type: User, id: 1}\n- {type: User, id: 2}\n- {type: User, id: 1}\n", wantReason: "S[2] (line 3, column 3): duplicate reviewer User 1; same as S[0]"},
		{name: "invalid element after a valid one is reported at its path", src: "- {type: User, id: 1}\n- {type: User, id: 0}\n", wantReason: "S[1].id (line 2, column 20): must be a positive integer; got 0"},
		{name: "mapping is rejected as a non-sequence", src: "type: User\nid: 1\n", wantReason: "S (line 1, column 1): must be a sequence"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.reviewerSet(doc.root, "S")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("reviewerSet() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("reviewerSet() error = %v", err)
			}
			if !slices.Equal(got.Reviewers(), tc.want) {
				t.Errorf("reviewerSet().Reviewers() = %v, want %v", got.Reviewers(), tc.want)
			}
			if got.String() != setting.ReviewerSetOf(tc.want).String() {
				t.Errorf("reviewerSet().String() = %s, want %s", got, setting.ReviewerSetOf(tc.want))
			}
		})
	}
}

// TestDocumentReviewer は、担当者 1 件の type と id の規則を確かめる。
//
//trace:checks FR-001
func TestDocumentReviewer(t *testing.T) {
	const base = "type: User\nid: 1234567\n"
	cases := []struct {
		name       string
		src        string
		want       setting.Reviewer
		wantReason string
	}{
		{name: "User with a positive id is read", src: base, want: setting.Reviewer{Type: setting.ReviewerUser, ID: 1234567}},
		{name: "Team is rejected with the reason", src: "type: Team\nid: 42\n", wantReason: `P.type (line 1, column 7): must be User; got "Team"; team reviewers are for organization-owned repositories, which reco does not support`},
		{name: "type with different letter case is rejected", src: "type: user\nid: 1\n", wantReason: `P.type (line 1, column 7): must be User; got "user"`},
		{name: "non-string type is rejected", src: "type: 1\nid: 1\n", wantReason: "P.type (line 1, column 7): must be a string"},
		{name: "missing type is rejected without defaulting to User", src: "id: 1\n", wantReason: `missing key "type"`},
		{name: "missing id is rejected", src: "type: User\n", wantReason: `missing key "id"`},
		{name: "zero id is rejected", src: "type: User\nid: 0\n", wantReason: "P.id (line 2, column 5): must be a positive integer; got 0"},
		{name: "quoted id is rejected", src: "type: User\nid: \"1\"\n", wantReason: `P.id (line 2, column 5): must be an integer; got "1"`},
		{name: "unknown key login is rejected", src: base + "login: octocat\n", wantReason: `unknown key "login"; expected type, id`},
		{name: "non-mapping element is rejected", src: "User\n", wantReason: "P (line 1, column 1): must be a mapping"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.reviewer(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("reviewer() error = %v, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("reviewer() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("reviewer() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
