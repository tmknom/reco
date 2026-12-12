package configuration

import (
	"reflect"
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

//trace:checks FR-001
func TestDocumentPatternsAllowedValue(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		want    []string
		wantErr string
	}{
		{name: "two items are read in declared order", src: "[b/*, a/*]\n", want: []string{"b/*", "a/*"}},
		{name: "one item is read", src: "[a/*]\n", want: []string{"a/*"}},
		{name: "empty sequence is read as non-nil empty", src: "[]\n", want: []string{}},
		{name: "items differing only in letter case are not duplicates", src: "[a/*, A/*]\n", want: []string{"a/*", "A/*"}},
		{name: "item with inner space is accepted", src: "[\"a b\"]\n", want: []string{"a b"}},
		{name: "null is rejected", src: "~\n", wantErr: "must not be null"},
		{name: "string is rejected as not a sequence", src: "a/*\n", wantErr: "must be a sequence"},
		{name: "mapping is rejected as not a sequence", src: "{a: 1}\n", wantErr: "must be a sequence"},
		{name: "empty string item is rejected", src: "[a/*, \"\"]\n", wantErr: `v[1] (line 1, column 7): must not be empty or have leading or trailing whitespace; got ""`},
		{name: "whitespace-only item is rejected", src: "[\" \"]\n", wantErr: `v[0] (line 1, column 2): must not be empty or have leading or trailing whitespace; got " "`},
		{name: "item with leading space is rejected", src: "[\" a\"]\n", wantErr: `v[0] (line 1, column 2): must not be empty or have leading or trailing whitespace; got " a"`},
		{name: "item with trailing space is rejected", src: "[\"a \"]\n", wantErr: `v[0] (line 1, column 2): must not be empty or have leading or trailing whitespace; got "a "`},
		{name: "item wrapped in no-break spaces is rejected", src: "[\"\\u00A0a\\u00A0\"]\n", wantErr: "v[0] (line 1, column 2): must not be empty or have leading or trailing whitespace"},
		{name: "null item is rejected", src: "[a/*, null]\n", wantErr: "v[1] (line 1, column 7): must not be null"},
		{name: "number item is rejected", src: "[a/*, 1]\n", wantErr: "v[1] (line 1, column 7): must be a string"},
		{name: "boolean item is rejected", src: "[a/*, true]\n", wantErr: "v[1] (line 1, column 7): must be a string"},
		{name: "nested sequence item is rejected", src: "[a/*, [b/*]]\n", wantErr: "v[1] (line 1, column 7): must be a string"},
		{name: "mapping item is rejected", src: "[a/*, {b: c}]\n", wantErr: "v[1] (line 1, column 7): must be a string"},
		{name: "tagged item is rejected", src: "[a/*, !!str b/*]\n", wantErr: "v[1] (line 1, column 7): explicit tags are not allowed"},
		{name: "duplicate item is rejected naming the earlier index", src: "[a/*, b/*, a/*]\n", wantErr: `v[2] (line 1, column 12): duplicate pattern "a/*"; same as v[0]`},
		{name: "item differing only in escape notation is rejected as a duplicate", src: "[\"a\", \"\\x61\"]\n", wantErr: `v[1] (line 1, column 7): duplicate pattern "a"; same as v[0]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.patternsAllowedValue(doc.root, "v")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("patternsAllowedValue() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("patternsAllowedValue() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("patternsAllowedValue() = %#v, want %#v", got, tc.want)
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

//trace:checks FR-001
func TestDocumentAccessLevelValue(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		want    setting.AccessLevel
		wantErr string
	}{
		{name: "none is accepted", src: "none\n", want: setting.AccessNone},
		{name: "organization is rejected with the reason it cannot be declared", src: "organization\n", wantErr: `must be none or user; got "organization"; organization is for organization-owned repositories, which reco does not support`},
		{name: "undefined enterprise is rejected", src: "enterprise\n", wantErr: `must be none or user; got "enterprise"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.accessLevelValue(doc.root, "v")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("accessLevelValue() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("accessLevelValue() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("accessLevelValue() = %q, want %q", got, tc.want)
			}
		})
	}
}

//trace:checks FR-001
func TestDeclarableAccessLevel(t *testing.T) {
	cases := []struct {
		level setting.AccessLevel
		want  bool
	}{
		{level: setting.AccessNone, want: true},
		{level: setting.AccessUser, want: true},
		{level: setting.AccessOrganization, want: false},
	}
	for _, tc := range cases {
		t.Run(string(tc.level), func(t *testing.T) {
			if got := declarableAccessLevel(tc.level); got != tc.want {
				t.Errorf("declarableAccessLevel(%q) = %t, want %t", tc.level, got, tc.want)
			}
		})
	}
}

func TestDeclarableAccessLevel_UndefinedLevelPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("declarableAccessLevel() did not panic for an undefined access level")
		}
	}()
	_ = declarableAccessLevel(setting.AccessLevel("enterprise"))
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
