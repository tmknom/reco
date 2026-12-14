package changeplanview

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// 変更予定の行と、その下に添える行を確かめる。添える行の並びは表示仕様に従う。
//
//trace:checks FR-005 FR-007 QR-002 INV-001
func TestPlannedChangeText(t *testing.T) {
	enabled := setting.BoolValue(true)
	requiresEnabled := settingdef.RequiresValue(enabled)
	noReviewers := changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers(), http.StatusUnprocessableEntity))
	alertsDisabled := changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.DependabotSecurityUpdates, setting.DependabotAlerts, requiresEnabled, http.StatusUnprocessableEntity))
	secretScanning := settingdef.UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled).OnlyWhenDesired(enabled)
	mergeMethods := settingdef.CombinationConstraint{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}}
	mergeCommitDisabled := changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.MergeCommit, setting.AllowMergeCommit, requiresEnabled, http.StatusUnprocessableEntity))
	squashMergeDisabled := changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.SquashMergeCommit, setting.AllowSquashMerge, requiresEnabled, http.StatusUnprocessableEntity))
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: true, PatternsAllowed: []string{"example/*"}}
	policy := setting.AllowedActionsPolicyValue
	disabled := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	notInUse := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions))
	const resumedDefaultSetup = "    Resumed settings: The default setup resumes with the configuration kept from before GitHub Actions was disabled, if it was configured then (reco cannot read it while GitHub Actions is disabled)\n"
	const possibleLoss = "    Side effect: GitHub may discard selected_actions if allowed_actions was \"selected\" before GitHub Actions was disabled (reco cannot read them while GitHub Actions is disabled)\n"
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "single setting mismatch is shown as current -> desired on one line",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  general.allow_auto_merge: false -> true\n",
		},
		{
			name: "criteria group mismatch shows the current and desired values on separate lines",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.SelectedActions),
				Observed: observation.Observed(setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{}})),
				Desired:  setting.SelectedActionsCriteriaValue(criteria), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  actions.permissions.selected_actions:\n" +
				"    github_owned_allowed: true, verified_allowed: false, patterns_allowed: []\n" +
				"    -> github_owned_allowed: true, verified_allowed: true, patterns_allowed: [\"example/*\"]\n",
		},
		{
			name: "not-comparable criteria group under a policy other than selected shows not in use as the repository state on separate lines",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: notInUse, Desired: setting.SelectedActionsCriteriaValue(criteria),
				Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  actions.permissions.selected_actions:\n" +
				"    (not in use)\n" +
				"    -> github_owned_allowed: true, verified_allowed: true, patterns_allowed: [\"example/*\"]\n",
		},
		{
			name: "not-comparable criteria group on disabled actions shows actions disabled as the repository state",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: disabled, Desired: setting.SelectedActionsCriteriaValue(criteria),
				Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  actions.permissions.selected_actions:\n" +
				"    (GitHub Actions disabled)\n" +
				"    -> github_owned_allowed: true, verified_allowed: true, patterns_allowed: [\"example/*\"]\n",
		},
		{
			name: "not-comparable policy that enables actions shows the repository state on one line and marks the desired value",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: policy(setting.AllowedActionsSelected),
				Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  actions.permissions.allowed_actions: (GitHub Actions disabled) -> selected (enables GitHub Actions)\n",
		},
		{
			name: "known change shows the side effect with the observed criteria under it",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policy(setting.AllowedActionsSelected)), Desired: policy(setting.AllowedActionsAll),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
			},
			want: "  actions.permissions.allowed_actions: selected -> all\n" +
				"    Side effect: GitHub discards the current selected_actions (github_owned_allowed: true, verified_allowed: true, patterns_allowed: [\"example/*\"])\n",
		},
		{
			// ポリシーは selected と観測しているため、Actions の無効を理由にした可能性の文で示さない
			name: "known change shows the side effect without a value when the criteria were not returned",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policy(setting.AllowedActionsSelected)), Desired: policy(setting.AllowedActionsAll),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
			},
			want: "  actions.permissions.allowed_actions: selected -> all\n" +
				"    Side effect: GitHub discards the current selected_actions (GitHub did not return the value)\n",
		},
		{
			name: "not-comparable setting shows the possible loss when the observed criteria are unavailable",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: policy(setting.AllowedActionsLocalOnly),
				Judgment:    changeplan.NotComparableJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: disabled}},
			},
			want: "  actions.permissions.allowed_actions: (GitHub Actions disabled) -> local_only (enables GitHub Actions)\n" +
				possibleLoss,
		},
		{
			name: "policy enabling actions shows the one resumed setting before the side effect",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: policy(setting.AllowedActionsLocalOnly),
				Judgment:        changeplan.NotComparableJudgment(changeplan.Applicable()),
				SideEffects:     []changeplan.SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: disabled}},
				ResumedSettings: resumedByActions(setting.SHAPinningRequired),
			},
			want: "  actions.permissions.allowed_actions: (GitHub Actions disabled) -> local_only (enables GitHub Actions)\n" +
				"    Resumed settings: GitHub Actions resumes with sha_pinning_required kept from before it was disabled (reco cannot read it while GitHub Actions is disabled)\n" +
				possibleLoss,
		},
		{
			name: "reenabling actions lists the resumed settings",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment:        changeplan.MismatchJudgment(changeplan.Applicable()),
				ResumedSettings: resumedByActions(setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired),
			},
			want: "  actions.permissions.enabled: false -> true\n" +
				"    Resumed settings: GitHub Actions resumes with allowed_actions, selected_actions, and sha_pinning_required kept from before it was disabled (reco cannot read them while GitHub Actions is disabled)\n",
		},
		{
			name: "reenabling actions on a public repository shows the default setup on its own resumed settings line",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				ResumedSettings: append(
					resumedByActions(setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired),
					changeplan.ResumedSetting{Setting: setting.DefaultSetupState, By: setting.ActionsEnabled, Certainty: changeplan.ResumesIfKept},
				),
			},
			want: "  actions.permissions.enabled: false -> true\n" +
				"    Resumed settings: GitHub Actions resumes with allowed_actions, selected_actions, and sha_pinning_required kept from before it was disabled (reco cannot read them while GitHub Actions is disabled)\n" +
				resumedDefaultSetup,
		},
		{
			name: "disabling actions shows that the configured default setup is treated as not configured",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))}},
			},
			want: "  actions.permissions.enabled: true -> false\n" +
				"    Side effect: GitHub treats the default setup as not configured until GitHub Actions is enabled again, keeping its configuration (currently configured)\n",
		},
		{
			name: "disabling actions shows that the default setup of an unknown state may be treated as not configured",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
			},
			want: "  actions.permissions.enabled: true -> false\n" +
				"    Side effect: GitHub may treat the default setup as not configured until GitHub Actions is enabled again, keeping its configuration (reco does not know its current state)\n",
		},
		{
			name: "disabling actions shows that the default setup whose state was not returned may be treated as not configured",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
			},
			want: "  actions.permissions.enabled: true -> false\n" +
				"    Side effect: GitHub may treat the default setup as not configured until GitHub Actions is enabled again, keeping its configuration (GitHub did not return its current state)\n",
		},
		{
			name: "reenabling actions with sha_pinning_required declared lists only the policy and the criteria",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment:        changeplan.MismatchJudgment(changeplan.Applicable()),
				ResumedSettings: resumedByActions(setting.AllowedActions, setting.SelectedActions),
			},
			want: "  actions.permissions.enabled: false -> true\n" +
				"    Resumed settings: GitHub Actions resumes with allowed_actions and selected_actions kept from before it was disabled (reco cannot read them while GitHub Actions is disabled)\n",
		},
		{
			name: "not-applicable change shows the applicability with the reason under it",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: disabled, Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(unresolvedConditionOf(setting.SHAPinningRequired)),
			},
			want: "  actions.permissions.sha_pinning_required: (GitHub Actions disabled) -> true\n" +
				"    Applicability: not applicable (GitHub Actions is disabled; declare enabled: true or allowed_actions to enable it)\n",
		},
		{
			name: "access_level of a public repository names the whole access mapping to remove because it is its only key",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsAccessLevel), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPublic)), Desired: setting.AccessLevelValue(setting.AccessNone),
				Judgment: changeplan.NotComparableJudgment(unchangeableConditionOf(setting.ActionsAccessLevel)),
			},
			want: "  actions.access.access_level: (public repository) -> none\n" +
				"    Applicability: not applicable (the repository is public; remove access, which applies only to private repositories)\n",
		},
		{
			name: "an unknown access_level names the whole access mapping to remove because it is its only key",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsAccessLevel), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue), Desired: setting.AccessLevelValue(setting.AccessNone),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
			},
			want: "  actions.access.access_level: (unknown value) -> none\n" +
				"    Applicability: not applicable (GitHub returned a value that reco does not know; remove access from the configuration)\n",
		},
		{
			name: "an unknown approval_policy names the whole fork_pr_contributor_approval mapping to remove because it is its only key",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ForkPullRequestApproval), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue),
				Desired:  setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
			},
			want: "  actions.fork_pr_contributor_approval.approval_policy: (unknown value) -> all_external_contributors\n" +
				"    Applicability: not applicable (GitHub returned a value that reco does not know; remove fork_pr_contributor_approval from the configuration)\n",
		},
		{
			name: "approval_policy of a private repository names the whole fork_pr_contributor_approval mapping to remove because it is its only key",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ForkPullRequestApproval), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
				Desired:  setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
				Judgment: changeplan.NotComparableJudgment(unchangeableConditionOf(setting.ForkPullRequestApproval)),
			},
			want: "  actions.fork_pr_contributor_approval.approval_policy: (private repository) -> all_external_contributors\n" +
				"    Applicability: not applicable (the repository is private; remove fork_pr_contributor_approval, which applies only to public repositories)\n",
		},
		{
			name: "shortening retention days shows one line without a side effect or a note",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.RetentionDays), Observed: observation.Observed(setting.RetentionDaysValue(90)), Desired: setting.RetentionDaysValue(30),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  actions.artifact_and_log_retention.days: 90 -> 30\n",
		},
		{
			name: "retention days over the maximum shows the declared days and the maximum",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.RetentionDays), Observed: observation.Observed(setting.RetentionDaysValue(90)), Desired: setting.RetentionDaysValue(120),
				Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableAboveMaximum(90)),
			},
			want: "  actions.artifact_and_log_retention.days: 90 -> 120\n" +
				"    Applicability: not applicable (120 days exceeds the maximum of 90 days that GitHub allows for this repository; declare days: 90 or less)\n",
		},
		{
			name: "prevent_self_review without reviewers shows the reason and how to fix it",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, "production")), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(noReviewers),
			},
			want: "  environments.production.prevent_self_review: false -> true\n" +
				"    Applicability: not applicable (the environment would have no required reviewers, which GitHub requires to set prevent_self_review; declare reviewers with at least one reviewer or remove prevent_self_review)\n",
		},
		{
			name: "wait_timer mismatch shows the minutes on one line",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "production")), Observed: observation.Observed(setting.WaitTimerValue(0)), Desired: setting.WaitTimerValue(30),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.wait_timer: 0 minutes -> 30 minutes\n",
		},
		{
			// 迂回を許すことは値の差分がそのまま示す変更の意味で、注記の対象にしない (Environments の設計の適用可能性と副作用)
			name: "can_admins_bypass mismatch to true shows the values on one line without a note",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, mustEnvironmentName(t, "production")), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.can_admins_bypass: false -> true\n",
		},
		{
			name: "private fork pull request workflows mismatch shows the values on separate lines and notes each enabled transmission in order",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows),
				Observed: observation.Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{})),
				Desired: setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
					RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true, SendSecretsAndVariables: true, RequireApprovalForForkPullRequestWorkflows: true,
				}),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				Notes:    []changeplan.PlannedChangeNote{{Kind: settingdef.NoteWriteTokensSentToForkWorkflows}, {Kind: settingdef.NoteSecretsAndVariablesSentToForkWorkflows}},
			},
			want: "  actions.fork_pr_workflows_private_repos:\n" +
				"    run_workflows_from_fork_pull_requests: false, send_write_tokens_to_workflows: false, send_secrets_and_variables: false, require_approval_for_fork_pr_workflows: false\n" +
				"    -> run_workflows_from_fork_pull_requests: true, send_write_tokens_to_workflows: true, send_secrets_and_variables: true, require_approval_for_fork_pr_workflows: true\n" +
				"    Note: Workflows triggered by pull requests from forks get a GITHUB_TOKEN with write permissions\n" +
				"    Note: Workflows triggered by pull requests from forks can use secrets and variables\n",
		},
		{
			name: "oidc subject mismatch shows the values on separate lines and notes the subject change",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.OIDCSubject),
				Observed: observation.Observed(setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true})),
				Desired:  setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}}),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				Notes:    []changeplan.PlannedChangeNote{{Kind: settingdef.NoteOIDCSubjectChanged}},
			},
			want: "  actions.oidc_subject:\n" +
				"    use_default: true\n" +
				"    -> use_default: false, include_claim_keys: [\"repo\", \"context\"]\n" +
				"    Note: This changes how the subject claim of OIDC tokens is composed; trust conditions in external cloud providers that match the current subject claim may stop matching\n",
		},
		{
			name: "private fork pull request workflows of a public repository show the repository state and the reason to remove fork_pr_workflows_private_repos",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPublic)),
				Desired:  setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true}),
				Judgment: changeplan.NotComparableJudgment(unchangeableConditionOf(setting.PrivateForkPullRequestWorkflows)),
			},
			want: "  actions.fork_pr_workflows_private_repos:\n" +
				"    (public repository)\n" +
				"    -> run_workflows_from_fork_pull_requests: true, send_write_tokens_to_workflows: false, send_secrets_and_variables: false, require_approval_for_fork_pr_workflows: false\n" +
				"    Applicability: not applicable (the repository is public; remove fork_pr_workflows_private_repos, which applies only to private repositories)\n",
		},
		{
			name: "applicable not-comparable sha_pinning_required shows no applicability",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: disabled, Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  actions.permissions.sha_pinning_required: (GitHub Actions disabled) -> true\n",
		},
		{
			name: "disabling dependabot alerts shows the dependency graph and the paused security updates as side effects in this order",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DependabotAlerts), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{
					{Kind: settingdef.SideEffectDependencyGraphDisabled},
					{Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, Observed: observation.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesPaused))},
				},
			},
			want: "  security.dependabot_alerts: true -> false\n" +
				"    Side effect: GitHub also disables the dependency graph\n" +
				"    Side effect: GitHub also disables dependabot_security_updates, which is currently true (paused by GitHub)\n",
		},
		{
			name: "enabling dependabot alerts shows that the dependency graph is enabled",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DependabotAlerts), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectDependencyGraphEnabled}},
			},
			want: "  security.dependabot_alerts: false -> true\n" +
				"    Side effect: GitHub also enables the dependency graph\n",
		},
		{
			name: "security updates with disabled alerts shows the reason to declare alerts",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.DependabotSecurityUpdates),
				Observed: observation.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)),
				Desired:  setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled),
				Judgment: changeplan.MismatchJudgment(alertsDisabled),
			},
			want: "  security.dependabot_security_updates: false -> true\n" +
				"    Applicability: not applicable (Dependabot alerts is disabled; declare dependabot_alerts: true to enable it)\n",
		},
		{
			name: "disabling security updates with disabled alerts shows both declaring alerts and removing its own key",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.DependabotSecurityUpdates),
				Observed: observation.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled)),
				Desired:  setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled),
				Judgment: changeplan.MismatchJudgment(alertsDisabled),
			},
			want: "  security.dependabot_security_updates: true -> false\n" +
				"    Applicability: not applicable (Dependabot alerts is disabled; declare dependabot_alerts: true to enable it, or remove dependabot_security_updates)\n",
		},
		{
			name: "secret scanning of a private repository shows the repository state and the reason to remove its own key",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)), Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(unchangeableConditionOf(setting.SecretScanningEnabled)),
			},
			want: "  security.secret_scanning: (private repository) -> true\n" +
				"    Applicability: not applicable (the repository is private; remove secret_scanning, which reco manages only on public repositories)\n",
		},
		{
			name: "private vulnerability reporting of a private repository names its own key to remove",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.PrivateVulnerabilityReportingEnabled), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)), Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(unchangeableConditionOf(setting.PrivateVulnerabilityReportingEnabled)),
			},
			want: "  security.private_vulnerability_reporting: (private repository) -> true\n" +
				"    Applicability: not applicable (the repository is private; remove private_vulnerability_reporting, which reco manages only on public repositories)\n",
		},
		{
			name: "default setup state mismatch is shown as current -> desired on one line",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.DefaultSetupState),
				Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  security.code_scanning_default_setup.state: not-configured -> configured\n",
		},
		{
			name: "default setup state of a private repository names the mapping to remove",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured),
				Judgment: changeplan.NotComparableJudgment(unchangeableConditionOf(setting.DefaultSetupState)),
			},
			want: "  security.code_scanning_default_setup.state: (private repository) -> configured\n" +
				"    Applicability: not applicable (the repository is private; remove code_scanning_default_setup, which reco manages only on public repositories)\n",
		},
		{
			name: "default setup state of an unknown value names the mapping to remove",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
			},
			want: "  security.code_scanning_default_setup.state: (unknown value) -> configured\n" +
				"    Applicability: not applicable (GitHub returned a value that reco does not know; remove code_scanning_default_setup from the configuration)\n",
		},
		{
			name: "default setup languages mismatch is shown with the quoted languages",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.DefaultSetupLanguages),
				Observed: observation.Observed(setting.CodeScanningLanguagesValue([]string{"go"})),
				Desired:  setting.CodeScanningLanguagesValue([]string{"actions", "go"}),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  security.code_scanning_default_setup.languages: [\"go\"] -> [\"actions\", \"go\"]\n",
		},
		{
			name: "default setup query suite while not configured is applicable when configuring",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.DefaultSetupState)),
				Desired:  setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended),
				Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  security.code_scanning_default_setup.query_suite: (default setup not configured) -> extended\n",
		},
		{
			name: "default setup threat model while not configured without configuring shows how to configure it",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupThreatModel), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.DefaultSetupState)),
				Desired:  setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal),
				Judgment: changeplan.NotComparableJudgment(unresolvedConditionOf(setting.DefaultSetupLanguages)),
			},
			want: "  security.code_scanning_default_setup.threat_model: (default setup not configured) -> remote_and_local\n" +
				"    Applicability: not applicable (the default setup is not configured; declare state: configured to configure it, or remove threat_model (or code_scanning_default_setup if no other key remains))\n",
		},
		{
			name: "enabling actions with the default setup declared not configured shows how to enable actions first",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(resumableDefaultSetup()),
			},
			want: "  actions.permissions.enabled: false -> true\n" +
				"    Applicability: not applicable (enabling GitHub Actions may resume the default setup that GitHub kept while it was disabled, so reco cannot confirm state: not-configured; " +
				"remove code_scanning_default_setup to enable GitHub Actions in this run, then declare it again and run again)\n",
		},
		{
			name: "default setup languages of a private repository name the mapping to remove",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
				Desired:  setting.CodeScanningLanguagesValue([]string{"go"}),
				Judgment: changeplan.NotComparableJudgment(unchangeableConditionOf(setting.DefaultSetupLanguages)),
			},
			want: "  security.code_scanning_default_setup.languages: (private repository) -> [\"go\"]\n" +
				"    Applicability: not applicable (the repository is private; remove code_scanning_default_setup, which reco manages only on public repositories)\n",
		},
		{
			name: "default setup query suite of an unknown value names its own key and the mapping when no other key remains",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue),
				Desired:  setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteDefault),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
			},
			want: "  security.code_scanning_default_setup.query_suite: (unknown value) -> default\n" +
				"    Applicability: not applicable (GitHub returned a value that reco does not know; remove query_suite (or code_scanning_default_setup if no other key remains) from the configuration)\n",
		},
		{
			name: "not configuring the default setup shows the discarded settings with their current values or that the value is unknown",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.DefaultSetupState),
				Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{
					{Kind: settingdef.SideEffectDefaultSetupLanguagesDiscarded, Observed: observation.Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"}))},
					{Kind: settingdef.SideEffectDefaultSetupQuerySuiteDiscarded, Observed: observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))},
					{Kind: settingdef.SideEffectDefaultSetupThreatModelDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)},
				},
			},
			want: "  security.code_scanning_default_setup.state: configured -> not-configured\n" +
				"    Side effect: GitHub discards the current languages of the default setup ([\"go\", \"actions\"])\n" +
				"    Side effect: GitHub discards the current query_suite of the default setup (extended)\n" +
				"    Side effect: GitHub discards the current threat_model of the default setup (reco does not know its current value)\n",
		},
		{
			name: "not configuring the default setup shows the discarded settings that were not returned without their values",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.DefaultSetupState),
				Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{
					{Kind: settingdef.SideEffectDefaultSetupLanguagesDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)},
					{Kind: settingdef.SideEffectDefaultSetupQuerySuiteDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)},
					{Kind: settingdef.SideEffectDefaultSetupThreatModelDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)},
				},
			},
			want: "  security.code_scanning_default_setup.state: configured -> not-configured\n" +
				"    Side effect: GitHub discards the current languages of the default setup (GitHub did not return the value)\n" +
				"    Side effect: GitHub discards the current query_suite of the default setup (GitHub did not return the value)\n" +
				"    Side effect: GitHub discards the current threat_model of the default setup (GitHub did not return the value)\n",
		},
		{
			name: "default setup state not returned names the mapping to remove",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableNotReturned)),
			},
			want: "  security.code_scanning_default_setup.state: (not returned) -> not-configured\n" +
				"    Applicability: not applicable (GitHub did not return the value; remove code_scanning_default_setup from the configuration)\n",
		},
		{
			name: "default setup languages not returned name their own key and the mapping when no other key remains",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned),
				Desired:  setting.CodeScanningLanguagesValue([]string{"go"}),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableNotReturned)),
			},
			want: "  security.code_scanning_default_setup.languages: (not returned) -> [\"go\"]\n" +
				"    Applicability: not applicable (GitHub did not return the value; remove languages (or code_scanning_default_setup if no other key remains) from the configuration)\n",
		},
		{
			name: "push protection with disabled secret scanning shows the reason to declare secret scanning",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.RepositoryPushProtection), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableUnsatisfiedPrerequisite(secretScanning)),
			},
			want: "  security.secret_scanning_push_protection: false -> true\n" +
				"    Applicability: not applicable (Secret scanning is disabled; declare secret_scanning: true to enable it)\n",
		},
		{
			name: "disabling secret scanning shows the push protection as a side effect with its current value",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Observed(setting.BoolValue(true))}},
			},
			want: "  security.secret_scanning: true -> false\n" +
				"    Side effect: GitHub also disables secret_scanning_push_protection, which is currently true\n",
		},
		{
			name: "push protection with secret scanning of an unknown value shows the reason to remove push protection",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.RepositoryPushProtection), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableUnknownValue)),
			},
			want: "  security.secret_scanning_push_protection: false -> true\n" +
				"    Applicability: not applicable (GitHub returned a value of secret_scanning that reco does not know; remove secret_scanning_push_protection from the configuration)\n",
		},
		{
			name: "disabling secret scanning shows that push protection of an unknown value may be disabled without its current value",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
			},
			want: "  security.secret_scanning: true -> false\n" +
				"    Side effect: GitHub may also disable secret_scanning_push_protection (reco does not know its current value)\n",
		},
		{
			name: "push protection with secret scanning not returned shows the reason to remove push protection",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.RepositoryPushProtection), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableNotReturned)),
			},
			want: "  security.secret_scanning_push_protection: false -> true\n" +
				"    Applicability: not applicable (GitHub did not return the value of secret_scanning; remove secret_scanning_push_protection from the configuration)\n",
		},
		{
			name: "disabling secret scanning shows that push protection not returned may be disabled without its current value",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
			},
			want: "  security.secret_scanning: true -> false\n" +
				"    Side effect: GitHub may also disable secret_scanning_push_protection (GitHub did not return its current value)\n",
		},
		{
			name: "disabling dependabot alerts shows that security updates of an unknown value may be disabled without its current value",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DependabotAlerts), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
				SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
			},
			want: "  security.dependabot_alerts: true -> false\n" +
				"    Side effect: GitHub may also disable dependabot_security_updates (reco does not know its current value)\n",
		},
		{
			name: "security updates of an unknown value show the disabled and paused combination and how to fix it in the reason",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue),
				Desired:  setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
			},
			want: "  security.dependabot_security_updates: (unknown value) -> false\n" +
				"    Applicability: not applicable (GitHub returned enabled: false with paused: true for dependabot_security_updates, which reco does not know; " +
				"check it in the repository settings on GitHub, or remove dependabot_security_updates from the configuration)\n",
		},
		{
			name: "disabling a merge method with one merge method left disabled names it and the declaration to enable it",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableCombination(mergeMethods, []setting.Key{setting.AllowRebaseMerge})),
			},
			want: "  general.allow_squash_merge: true -> false\n" +
				"    Applicability: not applicable (allow_rebase_merge is disabled, so no merge method would remain enabled; declare allow_rebase_merge: true to enable it)\n",
		},
		{
			name: "disabling a merge method with two merge methods left disabled names both and either declaration",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableCombination(mergeMethods, []setting.Key{setting.AllowMergeCommit, setting.AllowRebaseMerge})),
			},
			want: "  general.allow_squash_merge: true -> false\n" +
				"    Applicability: not applicable (allow_merge_commit and allow_rebase_merge are disabled, so no merge method would remain enabled; " +
				"declare allow_merge_commit: true or allow_rebase_merge: true to enable one of them)\n",
		},
		{
			name: "squash merge commit mismatch shows the title and message pairs on separate lines",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.SquashMergeCommit),
				Observed: observation.Observed(squashMergeCommitValue(setting.SquashMergeCommitTitleCommitOrPRTitle, setting.SquashMergeCommitMessageCommitMessages)),
				Desired:  squashMergeCommitValue(setting.SquashMergeCommitTitlePRTitle, setting.SquashMergeCommitMessagePRBody),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  general.squash_merge_commit:\n" +
				"    title: COMMIT_OR_PR_TITLE, message: COMMIT_MESSAGES\n" +
				"    -> title: PR_TITLE, message: PR_BODY\n",
		},
		{
			name: "merge commit mismatch with merge commit disabled names allow_merge_commit and merge_commit in the reason",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.MergeCommit),
				Observed: observation.Observed(setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle})),
				Desired:  setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessageBlank}),
				Judgment: changeplan.MismatchJudgment(mergeCommitDisabled),
			},
			want: "  general.merge_commit:\n" +
				"    title: MERGE_MESSAGE, message: PR_TITLE\n" +
				"    -> title: PR_TITLE, message: BLANK\n" +
				"    Applicability: not applicable (allow_merge_commit is disabled, and GitHub does not accept changes to merge_commit while it is disabled; declare allow_merge_commit: true or remove merge_commit)\n",
		},
		{
			name: "squash merge commit mismatch with squash merge disabled names allow_squash_merge and squash_merge_commit in the reason",
			s: changeplan.SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.SquashMergeCommit),
				Observed: observation.Observed(squashMergeCommitValue(setting.SquashMergeCommitTitleCommitOrPRTitle, setting.SquashMergeCommitMessageCommitMessages)),
				Desired:  squashMergeCommitValue(setting.SquashMergeCommitTitlePRTitle, setting.SquashMergeCommitMessagePRBody),
				Judgment: changeplan.MismatchJudgment(squashMergeDisabled),
			},
			want: "  general.squash_merge_commit:\n" +
				"    title: COMMIT_OR_PR_TITLE, message: COMMIT_MESSAGES\n" +
				"    -> title: PR_TITLE, message: PR_BODY\n" +
				"    Applicability: not applicable (allow_squash_merge is disabled, and GitHub does not accept changes to squash_merge_commit while it is disabled; declare allow_squash_merge: true or remove squash_merge_commit)\n",
		},
		{
			name: "merge commit with an unknown value shows the unknown value state and the reason to remove merge_commit",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.MergeCommit), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue),
				Desired:  setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
			},
			want: "  general.merge_commit:\n" +
				"    (unknown value)\n" +
				"    -> title: PR_TITLE, message: PR_BODY\n" +
				"    Applicability: not applicable (GitHub returned a value that reco does not know; remove merge_commit from the configuration)\n",
		},
		{
			name: "web_commit_signoff_required not returned shows the not returned state and the reason to remove it",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.WebCommitSignoffRequired), Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableNotReturned)),
			},
			want: "  general.web_commit_signoff_required: (not returned) -> true\n" +
				"    Applicability: not applicable (GitHub did not return the value; remove web_commit_signoff_required from the configuration)\n",
		},
		{
			name: "match is empty",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true),
				Judgment: changeplan.MatchJudgment(),
			},
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlannedChangeText_UndefinedSideEffectPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("plannedChangeText() did not panic for an undefined side effect")
		}
	}()
	_ = plannedChangeText(changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
		Judgment:    changeplan.MismatchJudgment(changeplan.Applicable()),
		SideEffects: []changeplan.SideEffect{{Observed: observation.Observed(setting.BoolValue(true))}},
	})
}

// 文を持たない期待値が含む状態と再開する設定を、ほかの文で黙って示さない。
func TestPlannedChangeText_ImpliedAndResumedWithoutTextPanics(t *testing.T) {
	plan := func(resumed []changeplan.ResumedSetting) changeplan.SettingPlan {
		return changeplan.SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
			Judgment: changeplan.MismatchJudgment(changeplan.Applicable()), ResumedSettings: resumed,
		}
	}
	cases := []struct {
		name string
		text func() string
	}{
		{name: "implied change of a setting other than actions", text: func() string {
			return impliedChangesText([]changeplan.ImpliedChange{{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Value: setting.BoolValue(true)}})
		}},
		{name: "implied change of actions to disabled", text: func() string {
			return impliedChangesText([]changeplan.ImpliedChange{{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Value: setting.BoolValue(false)}})
		}},
		{name: "kept value resumed by a setting other than actions", text: func() string {
			return plannedChangeText(plan([]changeplan.ResumedSetting{{Setting: setting.SHAPinningRequired, By: setting.DefaultSetupState, Certainty: changeplan.ResumesWithKeptValue}}))
		}},
		{name: "setting other than the default setup resumed if kept", text: func() string {
			return plannedChangeText(plan([]changeplan.ResumedSetting{{Setting: setting.SHAPinningRequired, By: setting.ActionsEnabled, Certainty: changeplan.ResumesIfKept}}))
		}},
		{name: "undefined certainty", text: func() string {
			return plannedChangeText(plan([]changeplan.ResumedSetting{{Setting: setting.SHAPinningRequired, By: setting.ActionsEnabled}}))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("text did not panic")
				}
			}()
			_ = tc.text()
		})
	}
}

func TestNotApplicableReasonText_UndefinedReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("notApplicableReasonText() did not panic for an undefined not-applicable reason")
		}
	}()
	_ = notApplicableReasonText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge)}, changeplan.Applicability{})
}

func TestPlannedChangeNoteText_UndefinedNotePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("plannedChangeNoteText() did not panic for an undefined planned change note")
		}
	}()
	_ = plannedChangeNoteText(changeplan.PlannedChangeNote{})
}

// 変更予定のマージ方式は宣言されているため、3つすべてが無効のまま残ることはない。
func TestNoMergeMethodEnabledText_AllMergeMethodsLeftDisabledPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("noMergeMethodEnabledText() did not panic for all merge methods left disabled")
		}
	}()
	_ = noMergeMethodEnabledText([]setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge})
}

// 観測が作らない理由は、ほかの理由の文言で黙って示さずに止める。
func TestRepositoryStateText_UndefinedReasonPanics(t *testing.T) {
	tests := []struct {
		name   string
		reason observation.UnavailableReason
	}{
		{"nil reason", nil},
		{"zero unverifiable reason", observation.UnverifiableReason(0)},
		{"zero upper setting state condition", observation.UpperSettingStateCondition{}},
		{"zero visibility condition", observation.VisibilityCondition{}},
		{"zero parent existence condition", observation.ParentExistenceCondition{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("repositoryStateText(%v) did not panic", tt.reason)
				}
			}()
			_ = repositoryStateText(tt.reason)
		})
	}
}

func TestRepositoryStateText(t *testing.T) {
	tests := []struct {
		reason observation.UnavailableReason
		want   string
	}{
		{observation.UpperSettingState(setting.ActionsEnabled), "(GitHub Actions disabled)"},
		{observation.UpperSettingState(setting.AllowedActions), "(not in use)"},
		{observation.UpperSettingState(setting.DefaultSetupState), "(default setup not configured)"},
		{observation.RepositoryVisibility(repository.VisibilityPublic), "(public repository)"},
		{observation.RepositoryVisibility(repository.VisibilityPrivate), "(private repository)"},
		{observation.ParentExistence(setting.EnvironmentResource), "(environment absent)"},
		{observation.UnverifiableExistenceUnknown, "(existence unknown)"},
		{observation.UnverifiableUninterpretedParts, "(uninterpreted parts)"},
		{observation.UnverifiableUnknownValue, UnknownValueText},
		{observation.UnverifiableNotReturned, "(not returned)"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := repositoryStateText(tt.reason); got != tt.want {
				t.Errorf("repositoryStateText(%v) = %q, want %q", tt.reason, got, tt.want)
			}
		})
	}
}

// TestRepositoryStateText_EveryReasonHasText は、観測不能の理由の一覧のどれにも文言があることを確かめる。
// 文言のない理由では止まるため、一覧に理由を足して文言を足し忘れると、この呼び出しで失敗する。
func TestRepositoryStateText_EveryReasonHasText(t *testing.T) {
	reasons := observation.RetrievalConditions()
	for _, reason := range observation.UnverifiableReasons() {
		reasons = append(reasons, reason)
	}
	for _, reason := range reasons {
		t.Run(fmt.Sprintf("listed reason %#v has a text", reason), func(t *testing.T) {
			_ = repositoryStateText(reason)
		})
	}
}

// 文を持たない前提、組み合わせ、範囲、参照先の種類の適用不能を、ほかの理由の文言で黙って示さない。
// 前提の設定が取得条件の上位の設定でもある前提は、成り立たなければ取得条件の理由になるため、前提の理由の文を持たない。
func TestNotApplicableReasonText_WithoutTextPanics(t *testing.T) {
	enabled := setting.BoolValue(true)
	cases := []struct {
		name string
		text func() string
	}{
		{name: "unsatisfied prerequisite of actions enabled", text: func() string {
			p := settingdef.PrerequisiteChangedWithout(setting.SHAPinningRequired, setting.ActionsEnabled, enabled)
			return notApplicableReasonText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Desired: enabled}, changeplan.NotApplicableUnsatisfiedPrerequisite(p))
		}},
		{name: "prerequisite unverifiable for uninterpreted parts", text: func() string {
			p := settingdef.UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled)
			return unverifiablePrerequisiteText(p, observation.UnverifiableUninterpretedParts)
		}},
		{name: "combination constraint other than merge methods", text: func() string {
			c := settingdef.CombinationConstraint{Members: []setting.Key{setting.HasIssues, setting.HasProjects}}
			return notApplicableReasonText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasIssues)}, changeplan.NotApplicableCombination(c, []setting.Key{setting.HasProjects}))
		}},
		{name: "value range of a setting other than retention days", text: func() string {
			return notApplicableReasonText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge)}, changeplan.NotApplicableAboveMaximum(90))
		}},
		{name: "reference to an undefined target", text: func() string {
			return referenceAbsentText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultBranch)}, 0, []string{"main"})
		}},
		{name: "unresolved retrieval condition under the policy, which the input validation resolves", text: func() string {
			return notApplicableReasonText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.SelectedActions)}, unresolvedConditionOf(setting.SelectedActions))
		}},
		{name: "unknown existence of a repository setting", text: func() string {
			return notApplicableReasonText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge)}, unverifiableValue(observation.UnverifiableExistenceUnknown))
		}},
		{name: "uninterpreted parts of a setting other than a repository resource", text: func() string {
			return unverifiableValueText(setting.EnvironmentReviewerSet, observation.UnverifiableUninterpretedParts)
		}},
		{name: "resumed value by a cause other than actions", text: func() string {
			e := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.HasIssues, settingdef.RequiresValue(enabled), setting.DefaultSetupState, setting.BoolValue(false)).RestoredOnReturn()
			return notApplicableReasonText(changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasIssues)}, changeplan.NotApplicableResumedValue(e))
		}},
		{name: "resumed value of a setting other than the default setup state", text: func() string {
			e := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.ActionsEnabled, settingdef.RequiresValue(enabled), setting.HasIssues, setting.BoolValue(false)).RestoredOnReturn()
			return resumedValueText(e)
		}},
		{name: "unchangeable condition of an undefined meaning", text: func() string {
			return unchangeableConditionText(settingdef.RetrievalInVisibility{Setting: setting.HasWiki, UnavailableIn: repository.VisibilityPrivate})
		}},
		{name: "undefined visibility", text: func() string { return visibilityText(0) }},
		// Ruleset の観測は知らない値と返らなかった値の理由を作らないため、存在しないことを宣言した Ruleset にこの文はない
		{name: "ruleset declared absent with an unknown value", text: func() string {
			return unverifiableAbsenceText(setting.RulesetResource, observation.UnverifiableUnknownValue)
		}},
		{name: "ruleset declared absent with a value not returned", text: func() string {
			return unverifiableAbsenceText(setting.RulesetResource, observation.UnverifiableNotReturned)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("text did not panic")
				}
			}()
			_ = tc.text()
		})
	}
}

// TestNotApplicableReasonText_EveryFactHasText は、設定の定義の事実から生じ得る適用不能のどれにも文があることを確かめる。
// 事実を足して文を足し忘れると、その適用不能を示すときに止まるため、計画を作る前に検出する。
// 前提の設定が取得条件の上位の設定でもある更新の前提は、成り立たなければ取得条件の理由になるため、前提の理由の文を持たない。
// Actions 許可ポリシーを上位とする取得条件は、文を持たない。
func TestNotApplicableReasonText_EveryFactHasText(t *testing.T) {
	definitions := settingdef.All()
	// planOf は、key の設定を期待値 desired にする変更予定で、判断 a を持つもの。Environment の中の設定は production の中の設定に、Ruleset は protect にする。
	planOf := func(key setting.Key, desired setting.Value, a changeplan.Applicability) changeplan.SettingPlan {
		unit := setting.RepositorySettingUnit
		switch {
		case key.HasEnvironmentName():
			unit = func(key setting.Key) setting.Unit {
				return setting.EnvironmentSettingUnit(key, mustEnvironmentName(t, "production"))
			}
		case key == setting.RulesetResource:
			unit = func(setting.Key) setting.Unit { return rulesetUnit(t, "protect") }
		}
		return changeplan.SettingPlan{Unit: unit(key), Desired: desired, Judgment: changeplan.MismatchJudgment(a)}
	}
	type textCase struct {
		name string
		s    changeplan.SettingPlan
	}
	// desiredValuesOf は、依存する設定 key の期待値になり得る値の代表を、向きごとに一つずつ返す。
	// 文は期待値で分かれることがある (Dependabot security updates を無効にする向きだけが宣言を消す直し方を添える) ため、前提が要る遷移の値をすべて通す。
	desiredValuesOf := func(key setting.Key) []setting.Value {
		switch {
		case key == setting.DependabotSecurityUpdates:
			return []setting.Value{
				setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled),
			}
		case key == setting.RepositoryPushProtection || key == setting.EnvironmentPreventSelfReview:
			return []setting.Value{setting.BoolValue(true), setting.BoolValue(false)}
		case key == setting.SquashMergeCommit:
			return []setting.Value{setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody})}
		case key == setting.MergeCommit:
			return []setting.Value{setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody})}
		}
		t.Fatalf("no desired value of %s; add one to check the text of its prerequisite", key)
		return nil
	}
	var cases []textCase
	for _, c := range definitions.UpperStateRetrievals {
		if c.Upper() == setting.AllowedActions {
			continue
		}
		cases = append(cases, textCase{name: "unresolved retrieval condition of " + string(c.Lower()), s: planOf(c.Lower(), setting.BoolValue(true), changeplan.NotApplicableUnresolvedCondition(c))})
	}
	for _, c := range definitions.VisibilityRetrievals {
		cases = append(cases, textCase{name: "visibility retrieval condition of " + string(c.Setting), s: planOf(c.Setting, setting.BoolValue(true), changeplan.NotApplicableUnchangeable(c))})
	}
	for _, e := range definitions.ValueSideEffects {
		if e.IsRestoredOnReturn() {
			cases = append(cases, textCase{name: "resumed value of " + string(e.Affected()), s: planOf(e.Cause(), setting.BoolValue(true), changeplan.NotApplicableResumedValue(e))})
		}
	}
	for _, n := range definitions.UnknownValueNotations {
		cases = append(cases, textCase{name: "unknown value notation of " + string(n.Setting), s: planOf(n.Setting, setting.BoolValue(true), unverifiableValue(observation.UnverifiableUnknownValue))})
	}
	// 値を確かめられない理由は設定によらないため、名前の同一性と解釈しない部分を持ち得るリポジトリリソースそのものと、ほかの設定の代表で確かめる
	parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}
	// 期待値は、存在しないことの宣言とそれ以外の両方で確かめる。削除だけが別の文を持つため
	for _, target := range []struct {
		unit    setting.Unit
		desired map[string]setting.Value
	}{
		{rulesetUnit(t, "protect"), map[string]setting.Value{"present": setting.RulesetValue(setting.Ruleset{}), "absent": setting.Absent()}},
		{setting.EnvironmentUnit(mustEnvironmentName(t, "production")), map[string]setting.Value{"present": setting.Present(), "absent": setting.Absent()}},
		{setting.RepositorySettingUnit(setting.AllowAutoMerge), map[string]setting.Value{"enabled": setting.BoolValue(true)}},
	} {
		unit := target.unit
		for _, reason := range observation.UnverifiableReasons() {
			if unit.Key() == setting.AllowAutoMerge && (reason == observation.UnverifiableExistenceUnknown || reason == observation.UnverifiableUninterpretedParts) {
				continue
			}
			var withParts []observation.UninterpretedPart
			if reason == observation.UnverifiableUninterpretedParts {
				withParts = parts
			}
			for name, desired := range target.desired {
				// Ruleset の観測は知らない値と返らなかった値の理由を作らない。存在しないことの宣言の文はこの組を持たず止まる
				if unit.Key() == setting.RulesetResource && name == "absent" && (reason == observation.UnverifiableUnknownValue || reason == observation.UnverifiableNotReturned) {
					continue
				}
				cases = append(cases, textCase{
					name: fmt.Sprintf("unverifiable value of %s to %s for %v", unit.String(), name, reason),
					s:    changeplan.SettingPlan{Unit: unit, Desired: desired, Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicableUnverifiableValue(reason, withParts))},
				})
			}
		}
	}
	for _, p := range definitions.UpdatePrerequisites {
		if len(definitions.UpperStateRetrievalsUnder(p.Prerequisite())) > 0 {
			continue
		}
		for _, desired := range desiredValuesOf(p.Dependent()) {
			if !p.AppliesTo(desired) {
				continue
			}
			cases = append(cases, textCase{
				name: fmt.Sprintf("unsatisfied prerequisite of %s to %s", p.Dependent(), ValueText(p.Dependent(), desired)),
				s:    planOf(p.Dependent(), desired, changeplan.NotApplicableUnsatisfiedPrerequisite(p)),
			})
			if p.Response() == settingdef.ResponseRejected {
				continue
			}
			for _, reason := range []observation.UnverifiableReason{observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned} {
				cases = append(cases, textCase{
					name: fmt.Sprintf("unverifiable prerequisite of %s to %s for %v", p.Dependent(), ValueText(p.Dependent(), desired), reason),
					s:    planOf(p.Dependent(), desired, changeplan.NotApplicableUnverifiablePrerequisite(p, reason)),
				})
			}
		}
	}
	for _, c := range definitions.CombinationConstraints {
		cases = append(cases, textCase{name: "combination of " + string(c.Members[0]), s: planOf(c.Members[0], setting.BoolValue(false), changeplan.NotApplicableCombination(c, c.Members[1:2]))})
	}
	for _, r := range definitions.ValueRanges {
		cases = append(cases, textCase{name: "value range of " + string(r.Setting), s: planOf(r.Setting, setting.RetentionDaysValue(91), changeplan.NotApplicableAboveMaximum(90))})
	}
	// referencePlanOf は、参照する設定 key の変更予定で、参照するものが存在しない見込みの名前 absent を伴うもの。
	// Ruleset の文は値を読まず存在しない名前だけを示すため、Ruleset の期待値は規則を持たない値にする。
	referencePlanOf := func(r settingdef.Reference) changeplan.SettingPlan {
		var unit setting.Unit
		var desired setting.Value
		switch {
		case r.Setting() == setting.DefaultBranch:
			unit, desired = setting.RepositorySettingUnit(r.Setting()), setting.DefaultBranchValue("develop")
		case r.Setting() == setting.RulesetResource:
			unit, desired = rulesetUnit(t, "protect"), setting.RulesetValue(setting.Ruleset{})
		default:
			t.Fatalf("no plan of %s; add one to check the text of its reference", r.Setting())
		}
		return changeplan.SettingPlan{Unit: unit, Desired: desired, Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableAbsentReference(r.Target(), []string{"develop"}))}
	}
	for _, r := range definitions.References {
		cases = append(cases, textCase{name: "reference of " + string(r.Setting()), s: referencePlanOf(r)})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := tc.s.Judgment.Applicability()
			if got := notApplicableReasonText(tc.s, a); got == "" {
				t.Error("notApplicableReasonText() = \"\", want a text")
			}
		})
	}
}

// 自己承認の禁止の副作用の観測不能は、値が返らなかったことに限られ、ほかの理由をその文言で黙って示さない。
func TestSideEffectText_PreventSelfReviewUnavailableForAnotherReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("sideEffectText() did not panic for prevent_self_review unavailable because the environment is absent")
		}
	}()
	s := changeplan.SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "production"))}
	_ = sideEffectText(s, changeplan.SideEffect{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource))})
}

// 構成済みの Default setup の3設定が知らない値と返らなかった値以外の理由で観測不能なのは、観測が作らない形のため、値を示せない文言で示さずに止める。
func TestDefaultSetupDiscardedText_UnavailableForAnotherReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("defaultSetupDiscardedText() did not panic for a setting unavailable because the default setup is not configured")
		}
	}()
	_ = defaultSetupDiscardedText("query_suite", observation.Unavailable[setting.Value](observation.UpperSettingState(setting.DefaultSetupState)))
}

// Default setup が未構成として扱われる副作用の観測不能は、知らない値か返らなかった値に限られ、ほかの理由をそれらの文言で黙って示さない。
// 非公開リポジトリでは副作用を添えないため、その理由は届かない。
func TestSideEffectText_DefaultSetupTreatedAsNotConfiguredUnavailableForAnotherReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("sideEffectText() did not panic for the default setup state unavailable because the repository is private")
		}
	}()
	s := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled)}
	_ = sideEffectText(s, changeplan.SideEffect{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate))})
}

// push protection の副作用の観測不能は、知らない値か返らなかった値に限られ、ほかの理由をそれらの文言で黙って示さない。
func TestSideEffectText_PushProtectionUnavailableForAnotherReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("sideEffectText() did not panic for push protection unavailable because the repository is private")
		}
	}()
	s := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled)}
	_ = sideEffectText(s, changeplan.SideEffect{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate))})
}

// Dependabot security updates の副作用の観測不能は、知らない値に限られ、ほかの理由を知らない値の文言で黙って示さない。
func TestSideEffectText_SecurityUpdatesUnavailableForAnotherReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("sideEffectText() did not panic for security updates unavailable because the repository is private")
		}
	}()
	s := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.DependabotAlerts)}
	_ = sideEffectText(s, changeplan.SideEffect{Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate))})
}

// 選択方式の Actions 許可条件の副作用の観測不能は、Actions の無効か値が返らなかったことに限られ、ほかの理由をそれらの文言で黙って示さない。
func TestSideEffectText_SelectedActionsUnavailableForAnotherReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("sideEffectText() did not panic for selected actions unavailable because the value is unknown")
		}
	}()
	s := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowedActions)}
	_ = sideEffectText(s, changeplan.SideEffect{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)})
}

func squashMergeCommitValue(title setting.SquashMergeCommitTitle, message setting.SquashMergeCommitMessage) setting.Value {
	return setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: title, Message: message})
}

// リポジトリの説明と Homepage の変更予定の行を確かめる。値の改行や制御文字、行の先頭に来る語が、変更計画のほかの行を偽装しないことを含む。
//
//trace:checks FR-005 QR-002
func TestPlannedChangeText_FreeFormSettings(t *testing.T) {
	freeForm := func(key setting.Key, observed, desired string) changeplan.SettingPlan {
		return changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.FreeFormValue(observed)), Desired: setting.FreeFormValue(desired), Judgment: changeplan.MismatchJudgment(changeplan.Applicable())}
	}
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "description update shows the quoted current and desired values on separate lines",
			s:    freeForm(setting.Description, "old", "Repository Configurator"),
			want: "  general.description:\n    \"old\"\n    -> \"Repository Configurator\"\n",
		},
		{
			name: "homepage set from unset shows the empty string as the current value",
			s:    freeForm(setting.Homepage, "", "https://example.com"),
			want: "  general.homepage:\n    \"\"\n    -> \"https://example.com\"\n",
		},
		{
			name: "newlines and control characters in the observed homepage are escaped and cannot forge a planned change",
			s:    freeForm(setting.Homepage, "x\n  general.allow_auto_merge: false -> true\x1b[0m", ""),
			want: "  general.homepage:\n    \"x\\n  general.allow_auto_merge: false -> true\\x1b[0m\"\n    -> \"\"\n",
		},
		{
			name: "desired description starting with a fixed label stays inside the quotes",
			s:    freeForm(setting.Description, "", "Note: x -> Side effect: y"),
			want: "  general.description:\n    \"\"\n    -> \"Note: x -> Side effect: y\"\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() = %q, want %q", got, tc.want)
			}
		})
	}
}

// デフォルトブランチの変更予定の行を確かめる。名前を引用して1行に示し、値が変わる変更予定に注記を添え、存在しないブランチには直し方を示す。
//
//trace:checks FR-005 FR-006 QR-002
func TestPlannedChangeText_DefaultBranch(t *testing.T) {
	const note = "    Note: New pull requests target the new default branch unless another branch is specified, rulesets that include ~DEFAULT_BRANCH apply to it instead of the current default branch, and scheduled workflows run on it\n"
	plan := func(applicability changeplan.Applicability) changeplan.SettingPlan {
		return changeplan.SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.DefaultBranch), Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("release/v1"),
			Judgment: changeplan.MismatchJudgment(applicability), Notes: []changeplan.PlannedChangeNote{{Kind: settingdef.NoteDefaultBranchChanged}},
		}
	}
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "default branch change shows the quoted names and notes what moves to the new branch",
			s:    plan(changeplan.Applicable()),
			want: "  general.default_branch: \"main\" -> \"release/v1\"\n" + note,
		},
		{
			name: "default branch change to an absent branch shows the reason with both fixes",
			s:    plan(changeplan.NotApplicableAbsentReference(settingdef.ReferenceBranch, []string{"release/v1"})),
			want: "  general.default_branch: \"main\" -> \"release/v1\"\n" +
				"    Applicability: not applicable (the branch \"release/v1\" does not exist on GitHub, and reco does not create branches; create the branch and run again, or declare default_branch with an existing branch)\n" +
				note,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() = %q, want %q", got, tc.want)
			}
		})
	}
}

// Topics の変更予定の行を確かめる。値を別の行に示し、外す名前と足す名前を表示仕様の集合の差分の形で添える。
//
//trace:checks FR-005 QR-002
func TestPlannedChangeText_Topics(t *testing.T) {
	topics := func(observed observation.SettingObservation[setting.Value], desired []string, judgment changeplan.Judgment) changeplan.SettingPlan {
		return changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.Topics), Observed: observed, Desired: setting.TopicsValue(desired), Judgment: judgment}
	}
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "topics update shows the removed names in the current order and the added names in the desired order",
			s:    topics(observation.Observed(setting.TopicsValue([]string{"go", "cli", "yaml"})), []string{"yaml", "reco", "go", "api"}, changeplan.MismatchJudgment(changeplan.Applicable())),
			want: "  general.topics:\n    [\"go\", \"cli\", \"yaml\"]\n    -> [\"yaml\", \"reco\", \"go\", \"api\"]\n" +
				"    Topics to remove: [\"cli\"]\n    Topics to add: [\"reco\", \"api\"]\n",
		},
		{
			name: "removing every topic shows every current name to remove",
			s:    topics(observation.Observed(setting.TopicsValue([]string{"go", "cli"})), []string{}, changeplan.MismatchJudgment(changeplan.Applicable())),
			want: "  general.topics:\n    [\"go\", \"cli\"]\n    -> []\n    Topics to remove: [\"go\", \"cli\"]\n",
		},
		{
			name: "adding to no topics shows only the names to add",
			s:    topics(observation.Observed(setting.TopicsValue([]string{})), []string{"go"}, changeplan.MismatchJudgment(changeplan.Applicable())),
			want: "  general.topics:\n    []\n    -> [\"go\"]\n    Topics to add: [\"go\"]\n",
		},
		{
			name: "a newline in an observed name is escaped and cannot forge a planned change",
			s:    topics(observation.Observed(setting.TopicsValue([]string{"x\n  general.allow_auto_merge: false -> true"})), []string{}, changeplan.MismatchJudgment(changeplan.Applicable())),
			want: "  general.topics:\n    [\"x\\n  general.allow_auto_merge: false -> true\"]\n    -> []\n" +
				"    Topics to remove: [\"x\\n  general.allow_auto_merge: false -> true\"]\n",
		},
		{
			name: "topics not returned show no names to remove or add",
			s: topics(observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), []string{"go"},
				changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableNotReturned))),
			want: "  general.topics:\n    (not returned)\n    -> [\"go\"]\n" +
				"    Applicability: not applicable (GitHub did not return the value; remove topics from the configuration)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() = %q, want %q", got, tc.want)
			}
		})
	}
}

// Repository Variable の変更予定の行を確かめる。作成と削除の absent の置き方は表示仕様に従う。
//
//trace:checks FR-005 FR-007 QR-002
func TestPlannedChangeText_RepositoryVariables(t *testing.T) {
	unit := setting.RepositoryVariableUnit(mustVariableName(t, "GO_VERSION"))
	variable := func(observed setting.Value, desired string) changeplan.SettingPlan {
		return changeplan.SettingPlan{Unit: unit, Observed: observation.Observed(observed), Desired: setting.VariableValue(desired), Judgment: changeplan.MismatchJudgment(changeplan.Applicable())}
	}
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{name: "value update shows the quoted current and desired values on one line", s: variable(setting.VariableValue("1.26"), "1.27"), want: "  actions.variables.GO_VERSION: \"1.26\" -> \"1.27\"\n"},
		{name: "creation shows absent without parentheses as the current value", s: variable(setting.Absent(), "1.27"), want: "  actions.variables.GO_VERSION: absent -> \"1.27\"\n"},
		{
			name: "deletion shows the value to be lost escaped on one line and absent as the desired value",
			s:    changeplan.SettingPlan{Unit: unit, Observed: observation.Observed(setting.VariableValue("line 1\nline 2\x01")), Desired: setting.Absent(), Judgment: changeplan.MismatchJudgment(changeplan.Applicable())},
			want: "  actions.variables.GO_VERSION: \"line 1\\nline 2\\x01\" -> absent\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() = %q, want %q", got, tc.want)
			}
		})
	}
}

// Environment Variable の変更予定の行を確かめる。absent と属する先がない状態の示し方は表示仕様に従う。
//
//trace:checks FR-005 FR-006 FR-007
func TestPlannedChangeText_EnvironmentVariables(t *testing.T) {
	unit := setting.EnvironmentVariableUnit(mustEnvironmentName(t, "production"), mustVariableName(t, "REGION"))
	variable := func(observed observation.SettingObservation[setting.Value], desired string, judgment changeplan.Judgment) changeplan.SettingPlan {
		return changeplan.SettingPlan{Unit: unit, Observed: observed, Desired: setting.VariableValue(desired), Judgment: judgment}
	}
	existenceUnknown := variable(observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), "ap-northeast-1", changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableExistenceUnknown)))
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "value update of an existing environment shows the quoted values under the environment path",
			s:    variable(observation.Observed(setting.VariableValue("ap-northeast-1")), "ap-northeast-3", changeplan.MismatchJudgment(changeplan.Applicable())),
			want: "  environments.production.variables.REGION: \"ap-northeast-1\" -> \"ap-northeast-3\"\n",
		},
		{
			name: "creation in an existing environment shows absent without parentheses",
			s:    variable(observation.Observed(setting.Absent()), "ap-northeast-1", changeplan.MismatchJudgment(changeplan.Applicable())),
			want: "  environments.production.variables.REGION: absent -> \"ap-northeast-1\"\n",
		},
		{
			name: "variable of an environment to create shows environment absent as the state",
			s:    variable(observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), "ap-northeast-1", changeplan.NotComparableJudgment(changeplan.Applicable())),
			want: "  environments.production.variables.REGION: (environment absent) -> \"ap-northeast-1\"\n",
		},
		{
			name: "declared absence in an environment to create shows environment absent and absent",
			s: changeplan.SettingPlan{
				Unit: unit, Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.Absent(), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.variables.REGION: (environment absent) -> absent\n",
		},
		{
			name: "variable of an environment whose existence is unknown shows the state and why it is not applicable",
			s:    existenceUnknown,
			want: "  environments.production.variables.REGION: (existence unknown) -> \"ap-northeast-1\"\n" +
				"    Applicability: not applicable (an environment on GitHub has a name reco cannot compare, such as one with non-ASCII characters; remove this environment from the configuration)\n",
		},
		{
			name: "declared absence of a variable in an environment whose existence is unknown keeps the text without the deletion of the environment",
			s: changeplan.SettingPlan{
				Unit: unit, Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Absent(),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableExistenceUnknown)),
			},
			want: "  environments.production.variables.REGION: (existence unknown) -> absent\n" +
				"    Applicability: not applicable (an environment on GitHub has a name reco cannot compare, such as one with non-ASCII characters; remove this environment from the configuration)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

// 担当者の集合の変更予定の行を確かめる。なくなる要素と加わる要素の行の並びと、該当する要素のない行を示さないことは表示仕様に従う。
//
//trace:checks FR-005 FR-006 FR-007
func TestPlannedChangeText_EnvironmentReviewerSet(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	octocat := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	hubot := setting.Reviewer{Type: setting.ReviewerUser, ID: 1234567}
	newcomer := setting.Reviewer{Type: setting.ReviewerUser, ID: 7654321}
	observedOf := func(logins map[setting.Reviewer]string, reviewers ...setting.Reviewer) observation.SettingObservation[setting.Value] {
		return observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: reviewers, Logins: logins})))
	}
	desiredOf := func(reviewers ...setting.Reviewer) setting.Value {
		return setting.ReviewerSetValue(setting.ReviewerSetOf(reviewers))
	}
	logins := map[setting.Reviewer]string{octocat: "octocat", hubot: "hubot"}
	plan := func(observed observation.SettingObservation[setting.Value], desired setting.Value, judgment changeplan.Judgment) changeplan.SettingPlan {
		return changeplan.SettingPlan{
			Unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production), Observed: observed,
			Desired: desired, Judgment: judgment,
		}
	}
	const head = "  environments.production.reviewers:\n"
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "matched reviewers are not shown",
			s:    plan(observedOf(logins, octocat), desiredOf(octocat), changeplan.MatchJudgment()),
			want: "",
		},
		{
			name: "removed and added reviewers show remove then add with logins copied to the desired value",
			s:    plan(observedOf(logins, octocat, hubot), desiredOf(octocat, newcomer), changeplan.MismatchJudgment(changeplan.Applicable())),
			want: head + "    [User 583231 (octocat), User 1234567 (hubot)]\n    -> [User 583231 (octocat), User 7654321]\n" +
				"    Reviewers to remove: [User 1234567 (hubot)]\n    Reviewers to add: [User 7654321]\n",
		},
		{
			name: "only added reviewers shows only Reviewers to add",
			s:    plan(observedOf(logins, octocat), desiredOf(octocat, newcomer), changeplan.MismatchJudgment(changeplan.Applicable())),
			want: head + "    [User 583231 (octocat)]\n    -> [User 583231 (octocat), User 7654321]\n    Reviewers to add: [User 7654321]\n",
		},
		{
			name: "reordering only shows no remove or add line",
			s:    plan(observedOf(logins, octocat, hubot), desiredOf(hubot, octocat), changeplan.MismatchJudgment(changeplan.Applicable())),
			want: head + "    [User 583231 (octocat), User 1234567 (hubot)]\n    -> [User 1234567 (hubot), User 583231 (octocat)]\n",
		},
		{
			name: "removing every reviewer shows an empty desired value and all current reviewers to remove",
			s:    plan(observedOf(logins, octocat), desiredOf(), changeplan.MismatchJudgment(changeplan.Applicable())),
			want: head + "    [User 583231 (octocat)]\n    -> []\n    Reviewers to remove: [User 583231 (octocat)]\n",
		},
		{
			name: "removing every reviewer with prevent_self_review true shows the side effect after the remove line",
			s: func() changeplan.SettingPlan {
				s := plan(observedOf(logins, octocat), desiredOf(), changeplan.MismatchJudgment(changeplan.Applicable()))
				s.SideEffects = []changeplan.SideEffect{{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: observation.Observed(setting.BoolValue(true))}}
				return s
			}(),
			want: head + "    [User 583231 (octocat)]\n    -> []\n    Reviewers to remove: [User 583231 (octocat)]\n" +
				"    Side effect: GitHub also discards prevent_self_review, which is currently true\n",
		},
		{
			name: "removing every reviewer with prevent_self_review not returned shows the possible loss without its current value",
			s: func() changeplan.SettingPlan {
				s := plan(observedOf(logins, octocat), desiredOf(), changeplan.MismatchJudgment(changeplan.Applicable()))
				s.SideEffects = []changeplan.SideEffect{{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}}
				return s
			}(),
			want: head + "    [User 583231 (octocat)]\n    -> []\n    Reviewers to remove: [User 583231 (octocat)]\n" +
				"    Side effect: GitHub may also discard prevent_self_review (GitHub did not return its current value)\n",
		},
		{
			name: "protection rule without reviewers shows the remark and no remove or add line",
			s:    plan(observedOf(nil), desiredOf(), changeplan.MismatchJudgment(changeplan.Applicable())),
			want: head + "    [] (protection rule without reviewers)\n    -> []\n",
		},
		{
			name: "environment absent shows the state and the desired value without logins",
			s:    plan(observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), desiredOf(octocat), changeplan.NotComparableJudgment(changeplan.Applicable())),
			want: head + "    (environment absent)\n    -> [User 583231]\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

// Environment とデプロイ元制限の方式の変更予定の行を確かめる。個別パターンの差分の行の並びは表示仕様に従う。
//
//trace:checks FR-005 FR-006 FR-007
func TestPlannedChangeText_Environments(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	protected := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches))
	all := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))
	selected := setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{
		{Type: setting.DeploymentPatternBranch, Name: "main"}, {Type: setting.DeploymentPatternTag, Name: "v*"},
	}))
	selectedOf := func(patterns ...setting.DeploymentPattern) setting.Value {
		return setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy(patterns))
	}
	branch := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: name}
	}
	tag := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: name}
	}
	const notApplicable = "    Applicability: not applicable (an environment on GitHub has a name reco cannot compare, such as one with non-ASCII characters; remove this environment from the configuration)\n"
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "matched environment is not shown",
			s:    changeplan.SettingPlan{Unit: setting.EnvironmentUnit(production), Judgment: changeplan.MatchJudgment()},
			want: "",
		},
		{
			name: "creation shows absent -> present",
			s:    changeplan.SettingPlan{Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: changeplan.MismatchJudgment(changeplan.Applicable())},
			want: "  environments.production: absent -> present\n",
		},
		{
			name: "mode of an environment to create shows environment absent as the state",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)),
				Desired: protected, Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.deployment_branch_policy: (environment absent) -> protected_branches\n",
		},
		{
			name: "mode changed from selected shows the patterns in the current value without a side effect",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(selected),
				Desired: all, Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.deployment_branch_policy:\n    selected [branch \"main\", tag \"v*\"]\n    -> all\n",
		},
		{
			name: "mode changed to selected shows three lines without pattern lines",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(all),
				Desired: selected, Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.deployment_branch_policy:\n    all\n    -> selected [branch \"main\", tag \"v*\"]\n",
		},
		{
			name: "environment absent to selected shows three lines without pattern lines",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)),
				Desired: selected, Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.deployment_branch_policy:\n    (environment absent)\n    -> selected [branch \"main\", tag \"v*\"]\n",
		},
		{
			name: "selected to selected with only added patterns shows only Patterns to add",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(selectedOf(branch("main"))),
				Desired: selectedOf(branch("main"), tag("v*")), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.deployment_branch_policy:\n    selected [branch \"main\"]\n    -> selected [branch \"main\", tag \"v*\"]\n    Patterns to add: [tag \"v*\"]\n",
		},
		{
			name: "selected to selected with only removed patterns shows only Patterns to remove",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(selectedOf(branch("main"), tag("v*"))),
				Desired: selectedOf(branch("main")), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.deployment_branch_policy:\n    selected [branch \"main\", tag \"v*\"]\n    -> selected [branch \"main\"]\n    Patterns to remove: [tag \"v*\"]\n",
		},
		{
			name: "selected to selected with both shows remove then add, in observed then declared order",
			s: changeplan.SettingPlan{
				Unit:     setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production),
				Observed: observation.Observed(selectedOf(branch("a"), branch("main"), branch("z"))),
				Desired:  selectedOf(branch("y"), branch("main"), branch("b")), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "  environments.production.deployment_branch_policy:\n    selected [branch \"a\", branch \"main\", branch \"z\"]\n    -> selected [branch \"y\", branch \"main\", branch \"b\"]\n" +
				"    Patterns to remove: [branch \"a\", branch \"z\"]\n    Patterns to add: [branch \"y\", branch \"b\"]\n",
		},
		{
			name: "environment whose existence is unknown shows the state and why it is not applicable",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentUnit(production), Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Present(),
				Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableExistenceUnknown)),
			},
			want: "  environments.production: (existence unknown) -> present\n" + notApplicable,
		},
		{
			name: "mode of an environment whose existence is unknown shows the same state",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown),
				Desired: protected, Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableExistenceUnknown)),
			},
			want: "  environments.production.deployment_branch_policy: (existence unknown) -> protected_branches\n" + notApplicable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plannedChangeText(tc.s); got != tc.want {
				t.Errorf("plannedChangeText() =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
