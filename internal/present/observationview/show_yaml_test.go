package observationview

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

var errWrite = errors.New("write failed")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

//trace:checks FR-004 QR-002
func TestWriteShowYAML(t *testing.T) {
	target := mustReference(t, "owner/repo")
	// 各ケースは、公開範囲ごとの基準のどちらかの一部を差し替えて作る。どのケースも同じ General の値にする
	private := privateObservationOfAllAreas()
	const (
		noRulesets          = "    # rulesets: none\n"
		privateRulesetLines = "    # rulesets: unavailable (the repository is private)\n"
		header              = "repositories:\n  - name: owner/repo\n"
		generalLines        = "    general:\n      delete_branch_on_merge: true\n      allow_auto_merge: false\n" +
			"      allow_squash_merge: true\n      allow_merge_commit: false\n      allow_rebase_merge: false\n      allow_update_branch: false\n" +
			"      squash_merge_commit:\n        title: COMMIT_OR_PR_TITLE\n        message: COMMIT_MESSAGES\n" +
			"      merge_commit:\n        title: MERGE_MESSAGE\n        message: PR_TITLE\n" +
			"      has_issues: false\n      has_projects: false\n      has_wiki: false\n      web_commit_signoff_required: false\n" +
			"      description: \"\"\n      homepage: \"\"\n" +
			"      topics: []\n      is_template: false\n" +
			"      has_pull_requests: true\n      pull_request_creation_policy: all\n      default_branch: \"main\"\n"
		allPermissions                      = "    actions:\n      permissions:\n        enabled: true\n        allowed_actions: all\n        sha_pinning_required: true\n"
		readOnlyWorkflow                    = "      workflow_permissions:\n        default_workflow_permissions: read\n        can_approve_pull_request_reviews: false\n"
		notSharedAccess                     = "      access:\n        access_level: none\n"
		privateForkPullRequestsAndRetention = "      # fork_pr_contributor_approval:\n      #   approval_policy: unavailable (the repository is private)\n" +
			"      fork_pr_workflows_private_repos:\n" +
			"        run_workflows_from_fork_pull_requests: false\n        send_write_tokens_to_workflows: false\n" +
			"        send_secrets_and_variables: false\n        require_approval_for_fork_pr_workflows: false\n" +
			"      artifact_and_log_retention:\n        days: 30 # maximum allowed: 400\n"
		defaultOIDCSubjectLines = "      oidc_subject:\n        use_default: true\n        use_immutable_subject: false\n"
		noVariable              = "      # variables: none\n"
		noEnvironment           = "    # environments: none\n"
		publicSecurity          = "    security:\n      dependabot_alerts: true\n      dependabot_security_updates: true\n" +
			"      secret_scanning: true\n      secret_scanning_push_protection: true\n      private_vulnerability_reporting: false\n" +
			"      code_scanning_default_setup:\n        state: not-configured\n"
		privateSecurity = "    security:\n      dependabot_alerts: true\n      dependabot_security_updates: true\n" +
			"      # secret_scanning: unavailable (the repository is private)\n" +
			"      # secret_scanning_push_protection: unavailable (the repository is private)\n" +
			"      # private_vulnerability_reporting: unavailable (the repository is private)\n" +
			"      # code_scanning_default_setup:\n      #   state: unavailable (the repository is private)\n"
	)
	cases := []struct {
		name     string
		observed observation.Result
		want     string
	}{
		{
			name:     "all areas of a private repository are shown in the configuration structure with rulesets after security, and the all policy omits the criteria",
			observed: private,
			want: header +
				generalLines +
				allPermissions + readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "opposite workflow and access values are shown as observed",
			observed: privateObservationOfAllAreas(
				observationtest.Setting(setting.DefaultWorkflowPermissions, setting.PermissionLevelValue(setting.PermissionWrite)),
				observationtest.Setting(setting.CanApprovePullRequestReviews, setting.BoolValue(true)),
				observationtest.Setting(setting.ActionsAccessLevel, setting.AccessLevelValue(setting.AccessUser)),
			),
			want: header +
				generalLines +
				allPermissions +
				"      workflow_permissions:\n        default_workflow_permissions: write\n        can_approve_pull_request_reviews: true\n" +
				"      access:\n        access_level: user\n" +
				privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "selected policy shows the three criteria with one quoted pattern per line",
			observed: privateObservationOfAllAreas(observationtest.ActionsSelecting(observation.Observed(setting.SelectedActionsCriteria{
				GitHubOwnedAllowed: true,
				VerifiedAllowed:    false,
				PatternsAllowed:    []string{"actions/checkout@v4", "example/*"},
			}), observation.Observed(false))),
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: true\n        allowed_actions: selected\n        selected_actions:\n" +
				"          github_owned_allowed: true\n          verified_allowed: false\n          patterns_allowed:\n" +
				"            - \"actions/checkout@v4\"\n            - \"example/*\"\n        sha_pinning_required: false\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "selected policy without patterns shows the empty sequence",
			observed: privateObservationOfAllAreas(observationtest.ActionsSelecting(
				observation.Observed(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: true}), observation.Observed(false),
			)),
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: true\n        allowed_actions: selected\n        selected_actions:\n" +
				"          github_owned_allowed: true\n          verified_allowed: true\n          patterns_allowed: []\n        sha_pinning_required: false\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name:     "disabled actions shows only enabled without the policy, the criteria, and sha_pinning_required",
			observed: privateObservationOfAllAreas(observationtest.ActionsDisabled()),
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: false\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name:     "public repository shows the settings readable only on public repositories, and access and private fork workflows as comments",
			observed: publicObservationOfAllAreas(observationtest.MaximumAllowed(setting.RetentionDays, 90)),
			want: header + generalLines + allPermissions + readOnlyWorkflow +
				"      # access:\n      #   access_level: unavailable (the repository is public)\n" +
				"      fork_pr_contributor_approval:\n        approval_policy: first_time_contributors\n" +
				"      # fork_pr_workflows_private_repos: unavailable (the repository is public)\n" +
				"      artifact_and_log_retention:\n        days: 30 # maximum allowed: 90\n" +
				defaultOIDCSubjectLines + noVariable + noEnvironment + publicSecurity + noRulesets,
		},
		{
			name:     "organization access level is shown as observed",
			observed: privateObservationOfAllAreas(observationtest.Setting(setting.ActionsAccessLevel, setting.AccessLevelValue(setting.AccessOrganization))),
			want: header + generalLines + allPermissions + readOnlyWorkflow +
				"      access:\n        access_level: organization\n" +
				privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "an unknown allowed_actions value is a comment, selected_actions is omitted, and sha_pinning_required is shown",
			observed: privateObservationOfAllAreas(observationtest.ActionsAllowing(
				observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue), observation.Observed(true),
			)),
			want: header + generalLines +
				"    actions:\n      permissions:\n        enabled: true\n" +
				"        # allowed_actions: unavailable (GitHub returned a value that reco does not know)\n" +
				"        sha_pinning_required: true\n" +
				readOnlyWorkflow + notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name: "an unknown default_workflow_permissions value is a comment and can_approve_pull_request_reviews is shown",
			observed: privateObservationOfAllAreas(
				observationtest.Unavailable(setting.DefaultWorkflowPermissions, observation.UnverifiableUnknownValue),
				observationtest.Setting(setting.CanApprovePullRequestReviews, setting.BoolValue(true)),
			),
			want: header + generalLines + allPermissions +
				"      workflow_permissions:\n        # default_workflow_permissions: unavailable (GitHub returned a value that reco does not know)\n        can_approve_pull_request_reviews: true\n" +
				notSharedAccess + privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
		{
			name:     "an unknown access_level value comments out the whole access key",
			observed: privateObservationOfAllAreas(observationtest.Unavailable(setting.ActionsAccessLevel, observation.UnverifiableUnknownValue)),
			want: header + generalLines + allPermissions + readOnlyWorkflow +
				"      # access:\n      #   access_level: unavailable (GitHub returned a value that reco does not know)\n" +
				privateForkPullRequestsAndRetention + defaultOIDCSubjectLines + noVariable + noEnvironment + privateSecurity + privateRulesetLines,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := WriteShowYAML(&out, target, tc.observed); err != nil {
				t.Fatalf("WriteShowYAML() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("WriteShowYAML() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}

	t.Run("write failure is returned", func(t *testing.T) {
		err := WriteShowYAML(failingWriter{}, target, private)
		if !errors.Is(err, errWrite) {
			t.Errorf("WriteShowYAML() error = %v, want %v", err, errWrite)
		}
	})
}

// TestWriteShowYAML_ShowsEveryRepositorySetting は、管理の単位に足した設定を YAML に書き忘れないことを確かめる。
// 選択方式の許可条件と構成済みの Default setup の下位の設定は、上位の設定の状態で行を示さなくなるため、行を示す状態にする。
// 観測不能を示すコメントの行もキーを示すため、キーが行の先頭に現れれば書いたとみなす。
//
//trace:checks FR-004
func TestWriteShowYAML_ShowsEveryRepositorySetting(t *testing.T) {
	observed := publicObservationOfAllAreas(
		observationtest.ActionsSelecting(observation.Observed(setting.SelectedActionsCriteria{}), observation.Observed(false)),
		observationtest.DefaultSetupConfigured(
			observation.Observed([]string{"go"}), observation.Observed(setting.CodeScanningQuerySuiteDefault), observation.Observed(setting.CodeScanningThreatModelRemote),
		),
	)
	var out bytes.Buffer
	if err := WriteShowYAML(&out, mustReference(t, "owner/repo"), observed); err != nil {
		t.Fatalf("WriteShowYAML() error = %v", err)
	}

	lines := map[string]int{}
	for line := range strings.Lines(out.String()) {
		// コメントの行の # と、コメントの中の入れ子の字下げを除き、キーを行の先頭にする
		key, _, found := strings.Cut(strings.TrimLeft(line, " #"), ":")
		if found {
			lines[key]++
		}
	}
	// キーの末尾の名前で照合するため、名前がちょうど一つの行に現れることまで求める。
	// 別の行と同じ名前の設定を足すと、書き忘れても見つかったことにならないよう、ここで失敗させて照合を見直させる
	for _, key := range setting.RepositorySettingUnits() {
		if got := lines[key.DeclaredKeyName()]; got != 1 {
			t.Errorf("got %d lines of %q for %s, want exactly 1, in\n%s", got, key.DeclaredKeyName(), key, out.String())
		}
	}
}

// TestWriteShowYAML_NarrowerScopeStops は、すべての設定の領域を読んでいない観測結果を、読んでいない値を補って書かずに止まることを確かめる。
// nil 参照のような runtime.Error で止まる誤った実装を通さないよう、invariant の関数が止める文字列であることまで確かめる。
func TestWriteShowYAML_NarrowerScopeStops(t *testing.T) {
	observed := observationtest.ResultOf(observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(true)))
	defer func() {
		if _, ok := recover().(string); !ok {
			t.Error("WriteShowYAML() did not stop with an invariant violation")
		}
	}()
	_ = WriteShowYAML(&bytes.Buffer{}, mustReference(t, "owner/repo"), observed)
}

func mustReference(t *testing.T, name string) repository.Reference {
	t.Helper()
	reference, err := repository.ParseReference(name)
	if err != nil {
		t.Fatalf("ParseReference(%q) error = %v", name, err)
	}
	return reference
}
