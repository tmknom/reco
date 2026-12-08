package observationview

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestWriteActionsPermissions_NotReturned は、値が返らなかった設定の行をコメントにし、ポリシーから理由を引き継いだ選択方式の Actions 許可条件の行は示さないことを確かめる。
//
//trace:checks FR-004 QR-002
func TestWriteActionsPermissions_NotReturned(t *testing.T) {
	notReturned := observation.UnverifiableNotReturned
	cases := []struct {
		name        string
		permissions observationtest.Option
		want        string
	}{
		{
			name:        "allowed_actions not returned is a comment and selected_actions with the inherited reason is omitted",
			permissions: observationtest.ActionsAllowing(observation.Unavailable[setting.AllowedActionsPolicy](notReturned), observation.Observed(true)),
			want: "      permissions:\n        enabled: true\n" +
				"        # allowed_actions: unavailable (GitHub did not return the value)\n" +
				"        sha_pinning_required: true\n",
		},
		{
			name:        "selected_actions not returned under the selected policy is a comment",
			permissions: observationtest.ActionsSelecting(observation.Unavailable[setting.SelectedActionsCriteria](notReturned), observation.Observed(false)),
			want: "      permissions:\n        enabled: true\n        allowed_actions: selected\n" +
				"        # selected_actions: unavailable (GitHub did not return the value)\n" +
				"        sha_pinning_required: false\n",
		},
		{
			name:        "sha_pinning_required not returned is a comment",
			permissions: observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Unavailable[bool](notReturned)),
			want: "      permissions:\n        enabled: true\n        allowed_actions: all\n" +
				"        # sha_pinning_required: unavailable (GitHub did not return the value)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeActionsPermissions(&b, observationtest.ResultOf(tc.permissions))
			if b.String() != tc.want {
				t.Errorf("writeActionsPermissions() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestWriteForkPullRequestApproval(t *testing.T) {
	cases := []struct {
		name     string
		approval observationtest.Option
		want     string
	}{
		{
			name:     "observed approval policy is shown as a declarable value",
			approval: observationtest.Setting(setting.ForkPullRequestApproval, setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors)),
			want:     "      fork_pr_contributor_approval:\n        approval_policy: all_external_contributors\n",
		},
		{
			name:     "private repository comments out the whole key so that no empty mapping remains",
			approval: observationtest.Unavailable(setting.ForkPullRequestApproval, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want:     "      # fork_pr_contributor_approval:\n      #   approval_policy: unavailable (the repository is private)\n",
		},
		{
			name:     "an unknown approval policy comments out the whole key with the unknown value text",
			approval: observationtest.Unavailable(setting.ForkPullRequestApproval, observation.UnverifiableUnknownValue),
			want:     "      # fork_pr_contributor_approval:\n      #   approval_policy: unavailable (GitHub returned a value that reco does not know)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeForkPullRequestApproval(&b, observationtest.ResultOf(tc.approval))
			if b.String() != tc.want {
				t.Errorf("writeForkPullRequestApproval() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestWritePrivateForkPullRequestWorkflows(t *testing.T) {
	cases := []struct {
		name      string
		workflows observationtest.Option
		want      string
	}{
		{
			name: "observed conditions are shown as declarable values in their own fields",
			workflows: observationtest.Setting(setting.PrivateForkPullRequestWorkflows, setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
				RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true,
			})),
			want: "      fork_pr_workflows_private_repos:\n" +
				"        run_workflows_from_fork_pull_requests: true\n" +
				"        send_write_tokens_to_workflows: false\n" +
				"        send_secrets_and_variables: true\n" +
				"        require_approval_for_fork_pr_workflows: false\n",
		},
		{
			name:      "public repository shows the setting group as one comment line",
			workflows: observationtest.Unavailable(setting.PrivateForkPullRequestWorkflows, observation.RepositoryVisibility(repository.VisibilityPublic)),
			want:      "      # fork_pr_workflows_private_repos: unavailable (the repository is public)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writePrivateForkPullRequestWorkflows(&b, observationtest.ResultOf(tc.workflows))
			if b.String() != tc.want {
				t.Errorf("writePrivateForkPullRequestWorkflows() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}
}

// TestWriteActionsSettings_UndefinedReasonPanics は、観測が作らない理由の観測不能を、ほかの理由の文言で示さず、行を黙って省きもしないことを確かめる。
// 対象の関数を直接呼び、ほかの行の書き込みが起こす panic と区別する。
// 観測結果は取得条件の事実を持たない設定に取得条件の理由を付けられないため、観測が作らない理由には、この設定の取得が作らない値を確かめられない理由を使う。
func TestWriteActionsSettings_UndefinedReasonPanics(t *testing.T) {
	uninterpreted := observation.UnverifiableUninterpretedParts
	notReturned := observation.UnverifiableNotReturned
	cases := []struct {
		name  string
		write func(b *strings.Builder)
	}{
		{name: "allowed_actions unavailable for a reason other than disabled actions, an unknown value, or a value not returned panics", write: func(b *strings.Builder) {
			writeActionsPermissions(b, observationtest.ResultOf(observationtest.ActionsAllowing(observation.Unavailable[setting.AllowedActionsPolicy](uninterpreted), observation.Observed(false))))
		}},
		{name: "selected_actions unavailable for a reason other than disabled actions, a policy other than selected, an unknown policy, or a value not returned panics", write: func(b *strings.Builder) {
			writeActionsPermissions(b, observationtest.ResultOf(observationtest.ActionsSelecting(observation.Unavailable[setting.SelectedActionsCriteria](uninterpreted), observation.Observed(false))))
		}},
		{name: "sha_pinning_required unavailable for a reason other than disabled actions or a value not returned panics", write: func(b *strings.Builder) {
			writeActionsPermissions(b, observationtest.ResultOf(observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Unavailable[bool](uninterpreted))))
		}},
		{name: "default_workflow_permissions unavailable for a reason other than an unknown value panics", write: func(b *strings.Builder) {
			writeWorkflowPermissions(b, observationtest.ResultOf(observationtest.Unavailable(setting.DefaultWorkflowPermissions, notReturned)))
		}},
		{name: "access level unavailable for a reason other than public or an unknown value panics", write: func(b *strings.Builder) {
			writeActionsAccess(b, observationtest.ResultOf(observationtest.Unavailable(setting.ActionsAccessLevel, notReturned)))
		}},
		{name: "approval policy unavailable for a reason other than private or an unknown value panics", write: func(b *strings.Builder) {
			writeForkPullRequestApproval(b, observationtest.ResultOf(observationtest.Unavailable(setting.ForkPullRequestApproval, notReturned)))
		}},
		{name: "private fork pull request workflow conditions unavailable for a reason other than public panic", write: func(b *strings.Builder) {
			writePrivateForkPullRequestWorkflows(b, observationtest.ResultOf(observationtest.Unavailable(setting.PrivateForkPullRequestWorkflows, notReturned)))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("did not panic")
				}
			}()
			tc.write(&strings.Builder{})
		})
	}
}
