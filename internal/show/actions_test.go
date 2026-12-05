package show

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestWriteActionsPermissions_NotReturned は、値が返らなかった設定の行をコメントにし、ポリシーから理由を引き継いだ選択方式の Actions 許可条件の行は示さないことを確かめる。
//
//trace:checks FR-004 QR-002
func TestWriteActionsPermissions_NotReturned(t *testing.T) {
	cases := []struct {
		name        string
		permissions github.ActionsPermissions
		want        string
	}{
		{
			name: "allowed_actions not returned is a comment and selected_actions with the inherited reason is omitted",
			permissions: github.ActionsPermissions{
				Enabled:            true,
				AllowedActions:     github.Unavailable[setting.AllowedActionsPolicy](github.UnavailableNotReturned),
				SHAPinningRequired: github.Observed(true),
				SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableNotReturned),
			},
			want: "      permissions:\n        enabled: true\n" +
				"        # allowed_actions: unavailable (GitHub did not return the value)\n" +
				"        sha_pinning_required: true\n",
		},
		{
			name: "selected_actions not returned under the selected policy is a comment",
			permissions: github.ActionsPermissions{
				Enabled:            true,
				AllowedActions:     github.Observed(setting.AllowedActionsSelected),
				SHAPinningRequired: github.Observed(false),
				SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableNotReturned),
			},
			want: "      permissions:\n        enabled: true\n        allowed_actions: selected\n" +
				"        # selected_actions: unavailable (GitHub did not return the value)\n" +
				"        sha_pinning_required: false\n",
		},
		{
			name: "sha_pinning_required not returned is a comment",
			permissions: github.ActionsPermissions{
				Enabled:            true,
				AllowedActions:     github.Observed(setting.AllowedActionsAll),
				SHAPinningRequired: github.Unavailable[bool](github.UnavailableNotReturned),
				SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableNotInUse),
			},
			want: "      permissions:\n        enabled: true\n        allowed_actions: all\n" +
				"        # sha_pinning_required: unavailable (GitHub did not return the value)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeActionsPermissions(&b, tc.permissions)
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
		approval github.ForkPullRequestApproval
		want     string
	}{
		{
			name:     "observed approval policy is shown as a declarable value",
			approval: github.ForkPullRequestApproval{ApprovalPolicy: github.Observed(setting.ForkPullRequestApprovalAllExternalContributors)},
			want:     "      fork_pr_contributor_approval:\n        approval_policy: all_external_contributors\n",
		},
		{
			name:     "private repository comments out the whole key so that no empty mapping remains",
			approval: github.ForkPullRequestApproval{ApprovalPolicy: github.Unavailable[setting.ForkPullRequestApprovalPolicy](github.UnavailablePrivateRepository)},
			want:     "      # fork_pr_contributor_approval:\n      #   approval_policy: unavailable (the repository is private)\n",
		},
		{
			name:     "an unknown approval policy comments out the whole key with the unknown value text",
			approval: github.ForkPullRequestApproval{ApprovalPolicy: github.Unavailable[setting.ForkPullRequestApprovalPolicy](github.UnavailableUnknownValue)},
			want:     "      # fork_pr_contributor_approval:\n      #   approval_policy: unavailable (GitHub returned a value that reco does not know)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeForkPullRequestApproval(&b, tc.approval)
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
		workflows github.PrivateForkPullRequestWorkflows
		want      string
	}{
		{
			name: "observed conditions are shown as declarable values in their own fields",
			workflows: github.PrivateForkPullRequestWorkflows{Conditions: github.Observed(setting.PrivateForkPullRequestWorkflowConditions{
				RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true,
			})},
			want: "      fork_pr_workflows_private_repos:\n" +
				"        run_workflows_from_fork_pull_requests: true\n" +
				"        send_write_tokens_to_workflows: false\n" +
				"        send_secrets_and_variables: true\n" +
				"        require_approval_for_fork_pr_workflows: false\n",
		},
		{
			name:      "public repository shows the setting group as one comment line",
			workflows: github.PrivateForkPullRequestWorkflows{Conditions: github.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](github.UnavailablePublicRepository)},
			want:      "      # fork_pr_workflows_private_repos: unavailable (the repository is public)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writePrivateForkPullRequestWorkflows(&b, tc.workflows)
			if b.String() != tc.want {
				t.Errorf("writePrivateForkPullRequestWorkflows() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}
}

// TestWriteActionsSettings_UndefinedReasonPanics は、観測が作らない理由の観測不能を、ほかの理由の文言で示さず、行を黙って省きもしないことを確かめる。
// 対象の関数を直接呼び、ほかの行の書き込みが起こす panic と区別する。
func TestWriteActionsSettings_UndefinedReasonPanics(t *testing.T) {
	cases := []struct {
		name  string
		write func(b *strings.Builder)
	}{
		{name: "allowed_actions unavailable for a reason other than disabled actions, an unknown value, or a value not returned panics", write: func(b *strings.Builder) {
			writeActionsPermissions(b, github.ActionsPermissions{
				Enabled:            true,
				AllowedActions:     github.Unavailable[setting.AllowedActionsPolicy](github.UnavailablePublicRepository),
				SHAPinningRequired: github.Observed(false),
				SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailablePublicRepository),
			})
		}},
		{name: "selected_actions unavailable for a reason other than disabled actions, a policy other than selected, an unknown policy, or a value not returned panics", write: func(b *strings.Builder) {
			writeActionsPermissions(b, github.ActionsPermissions{
				Enabled:            true,
				AllowedActions:     github.Observed(setting.AllowedActionsSelected),
				SHAPinningRequired: github.Observed(false),
				SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailablePublicRepository),
			})
		}},
		{name: "sha_pinning_required unavailable for a reason other than disabled actions or a value not returned panics", write: func(b *strings.Builder) {
			writeActionsPermissions(b, github.ActionsPermissions{
				Enabled:            true,
				AllowedActions:     github.Observed(setting.AllowedActionsAll),
				SHAPinningRequired: github.Unavailable[bool](github.UnavailablePublicRepository),
				SelectedActions:    github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableNotInUse),
			})
		}},
		{name: "default_workflow_permissions unavailable for a reason other than an unknown value panics", write: func(b *strings.Builder) {
			writeWorkflowPermissions(b, github.WorkflowPermissions{DefaultWorkflowPermissions: github.Unavailable[setting.PermissionLevel](github.UnavailableActionsDisabled)})
		}},
		{name: "access level unavailable for a reason other than public or an unknown value panics", write: func(b *strings.Builder) {
			writeActionsAccess(b, github.ActionsAccess{AccessLevel: github.Unavailable[setting.AccessLevel](github.UnavailableActionsDisabled)})
		}},
		{name: "approval policy unavailable for a reason other than private or an unknown value panics", write: func(b *strings.Builder) {
			writeForkPullRequestApproval(b, github.ForkPullRequestApproval{ApprovalPolicy: github.Unavailable[setting.ForkPullRequestApprovalPolicy](github.UnavailablePublicRepository)})
		}},
		{name: "private fork pull request workflow conditions unavailable for a reason other than public panic", write: func(b *strings.Builder) {
			writePrivateForkPullRequestWorkflows(b, github.PrivateForkPullRequestWorkflows{Conditions: github.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](github.UnavailablePrivateRepository)})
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
