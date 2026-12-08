package apply

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks QR-002
func TestUnavailableConfirmationText(t *testing.T) {
	variable := setting.EnvironmentVariableUnit(mustEnvironmentName(t, "staging"), mustVariableName(t, "REGION"))
	ruleset := setting.RulesetUnit(mustRulesetName(t, "protect"))
	cases := []struct {
		name   string
		unit   setting.Unit
		reason observation.UnavailableReason
		want   string
	}{
		{name: "actions disabled is not in effect", unit: setting.RepositorySettingUnit(setting.AllowedActions), reason: observation.UpperSettingState(setting.ActionsEnabled), want: "not in effect (GitHub Actions is disabled)"},
		{name: "policy other than selected is not in effect", unit: setting.RepositorySettingUnit(setting.SelectedActions), reason: observation.UpperSettingState(setting.AllowedActions), want: `not in effect (allowed_actions is not "selected")`},
		{name: "public repository is not in effect", unit: setting.RepositorySettingUnit(setting.ActionsAccessLevel), reason: observation.RepositoryVisibility(repository.VisibilityPublic), want: "not in effect (the repository is public)"},
		{name: "absent environment is not in effect", unit: variable, reason: observation.ParentExistence(setting.EnvironmentResource), want: "not in effect (the environment does not exist)"},
		{name: "private repository is not in effect", unit: ruleset, reason: observation.RepositoryVisibility(repository.VisibilityPrivate), want: "not in effect (the repository is private)"},
		{name: "default setup not configured is not in effect", unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), reason: observation.UpperSettingState(setting.DefaultSetupState), want: "not in effect (default setup not configured)"},
		// 判定できない名前と解釈しない部分は、宣言が効いていないのではなく reco が確かめられなかったことを表すため、not in effect と示さない
		{name: "environment existence unknown is not confirmed as environment existence", unit: variable, reason: observation.UnverifiableExistenceUnknown, want: "not confirmed (environment existence unknown)"},
		{name: "ruleset existence unknown is not confirmed as ruleset existence", unit: ruleset, reason: observation.UnverifiableExistenceUnknown, want: "not confirmed (ruleset existence unknown)"},
		{name: "uninterpreted parts are not confirmed", unit: ruleset, reason: observation.UnverifiableUninterpretedParts, want: "not confirmed (the ruleset contains parts that reco does not interpret)"},
		// 知らない値も、宣言が効いていないのではなく reco が確かめられなかったことを表す
		{name: "unknown value is not confirmed whatever the setting", unit: setting.RepositorySettingUnit(setting.AllowedActions), reason: observation.UnverifiableUnknownValue, want: "not confirmed (GitHub returned a value that reco does not know)"},
		// 返らなかった値も、宣言が効いていないのではなく reco が確かめられなかったことを表す
		{name: "value not returned is not confirmed whatever the setting", unit: setting.RepositorySettingUnit(setting.Topics), reason: observation.UnverifiableNotReturned, want: "not confirmed (GitHub did not return the value)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 確認失敗の形を変えるのは期待値が存在しないことだけのため、どの行も同じ期待値で作る
			if got := unavailableConfirmationText(confirmationUnavailable(tc.unit, tc.reason, setting.BoolValue(true))); got != tc.want {
				t.Errorf("unavailableConfirmationText() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("uninterpreted parts left after a ruleset deletion are not in effect", func(t *testing.T) {
		confirmation := confirmationUnavailable(ruleset, observation.UnverifiableUninterpretedParts, setting.Absent())
		if want := "not in effect (the ruleset contains parts that reco does not interpret)"; unavailableConfirmationText(confirmation) != want {
			t.Errorf("unavailableConfirmationText() = %q, want %q", unavailableConfirmationText(confirmation), want)
		}
	})

	// 観測が作らない組を、ほかの種類の文言で黙って埋めない
	panicCases := []struct {
		name         string
		confirmation desiredStateConfirmation
	}{
		{name: "undefined reason panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset}, failure: confirmationFailureNotConfirmed}},
		{name: "existence unknown of a setting without a name panics", confirmation: confirmationUnavailable(setting.RepositorySettingUnit(setting.AllowAutoMerge), observation.UnverifiableExistenceUnknown, setting.BoolValue(true))},
		{name: "uninterpreted parts of a setting other than a ruleset panic", confirmation: confirmationUnavailable(variable, observation.UnverifiableUninterpretedParts, setting.VariableValue("tokyo"))},
		{name: "uninterpreted parts of a setting other than a ruleset against the absence panic", confirmation: confirmationUnavailable(variable, observation.UnverifiableUninterpretedParts, setting.Absent())},
		{name: "not-in-effect reason of a not-confirmed failure panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset, reason: observation.RepositoryVisibility(repository.VisibilityPrivate)}, failure: confirmationFailureNotConfirmed}},
		{name: "undefined reason of a not-in-effect failure panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset}, failure: confirmationFailureNotInEffect}},
		{name: "not-confirmed reason of a not-in-effect failure panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset, reason: observation.UnverifiableUnknownValue}, failure: confirmationFailureNotInEffect}},
		{name: "zero upper setting state condition of a not-in-effect failure panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset, reason: observation.UpperSettingStateCondition{}}, failure: confirmationFailureNotInEffect}},
		{name: "zero visibility condition of a not-in-effect failure panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset, reason: observation.VisibilityCondition{}}, failure: confirmationFailureNotInEffect}},
		{name: "zero parent existence condition of a not-in-effect failure panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset, reason: observation.ParentExistenceCondition{}}, failure: confirmationFailureNotInEffect}},
		{name: "undefined failure panics", confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: ruleset, reason: observation.RepositoryVisibility(repository.VisibilityPrivate)}}},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("unavailableConfirmationText() did not panic")
				}
			}()
			_ = unavailableConfirmationText(tc.confirmation)
		})
	}
}

// TestNotInEffectText_EveryRetrievalConditionHasText は、取得条件の一覧のどれにも、効いていない確認失敗の文言があることを確かめる。
// 文言のない条件では止まるため、一覧に条件を足して文言を足し忘れると、この呼び出しで失敗する。
func TestNotInEffectText_EveryRetrievalConditionHasText(t *testing.T) {
	ruleset := setting.RulesetUnit(mustRulesetName(t, "protect"))
	for _, condition := range observation.RetrievalConditions() {
		t.Run(fmt.Sprintf("listed condition %#v has a text", condition), func(t *testing.T) {
			_ = notInEffectText(unavailableManagedSetting{unit: ruleset, reason: condition})
		})
	}
}

// TestOutsideChangeText は、変更対象外の設定の予期しない変化を、Other settings: の行に名前と両側の値で示す規則を確かめる。
//
//trace:checks INV-001 QR-002
func TestOutsideChangeText(t *testing.T) {
	cases := []struct {
		name   string
		change unexpectedOutsideChange
		want   string
	}{
		{
			name:   "repository setting is named by its key with both values",
			change: boolOutsideChange(setting.DeleteBranchOnMerge, false, true),
			want:   "Other settings: general.delete_branch_on_merge changed false -> true (cause not determined)",
		},
		{
			name:   "wait timer is named under the declared environment name",
			change: waitTimerOutsideChange(t, "staging", 30, 10),
			want:   "Other settings: environments.staging.wait_timer changed 30 minutes -> 10 minutes (cause not determined)",
		},
		{
			name:   "deployment branch policy shows the mode names",
			change: modeOutsideChange(t, "staging", setting.DeploymentBranchPolicyAll, setting.DeploymentBranchPolicySelected),
			want:   "Other settings: environments.staging.deployment_branch_policy changed all -> selected (cause not determined)",
		},
		{
			name: "reviewers are shown without logins",
			change: environmentOutsideChange(t, "staging", setting.EnvironmentReviewerSet,
				observedReviewers(reviewerSetWithLogin(1, "octocat")), observedReviewers(reviewerSetWithLogin(2, "hubot"))),
			want: "Other settings: environments.staging.reviewers changed [User 1] -> [User 2] (cause not determined)",
		},
		{
			name:   "omitted item is named under its setting",
			change: immutableSubjectOutsideChange(false, true),
			want:   "Other settings: actions.oidc_subject.use_immutable_subject changed false -> true (cause not determined)",
		},
		{
			name:   "unknown value before the update is shown as unknown value",
			change: outsideChange(setting.RepositorySettingUnit(setting.AllowedActions), unknownOutside(), observedOutside(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll))),
			want:   "Other settings: actions.permissions.allowed_actions changed (unknown value) -> all (cause not determined)",
		},
		{
			name:   "unknown value after the update is shown as unknown value",
			change: outsideChange(setting.RepositorySettingUnit(setting.SHAPinningRequired), observedOutside(setting.BoolValue(true)), unknownOutside()),
			want:   "Other settings: actions.permissions.sha_pinning_required changed true -> (unknown value) (cause not determined)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := outsideChangeText(tc.change); got != tc.want {
				t.Errorf("outsideChangeText() = %q, want %q", got, tc.want)
			}
		})
	}
}

//trace:checks FR-013 INV-005
func TestChangesError(t *testing.T) {
	target := mustReference(t, "owner/repo")

	t.Run("all complete have no error", func(t *testing.T) {
		records := []changeRecord{completedRecord(deleteBranchOnMergeChange()), completedRecord(allowAutoMergeChange())}
		if err := changesError(records, target); err != nil {
			t.Errorf("changesError() = %v, want nil", err)
		}
	})

	t.Run("not attempted without a cause is an error naming the target", func(t *testing.T) {
		records := []changeRecord{{change: allowAutoMergeChange(), operations: []operationRecord{{precondition: identityMismatchedPrecondition()}}}}
		err := changesError(records, target)
		if err == nil || !strings.Contains(err.Error(), "owner/repo") {
			t.Errorf("changesError() = %v, want an error containing the target", err)
		}
	})

	t.Run("failed wraps the cause without repeating the target it names", func(t *testing.T) {
		cause := fmt.Errorf("update repository owner/repo: %w", observation.ErrForbidden)
		records := []changeRecord{{change: allowAutoMergeChange(), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: cause})}}}
		err := changesError(records, target)
		if !errors.Is(err, observation.ErrForbidden) {
			t.Errorf("changesError() = %v, want it to wrap %v", err, observation.ErrForbidden)
		}
		if n := strings.Count(err.Error(), "owner/repo"); n != 1 {
			t.Errorf("changesError() = %q, want the target once, got %d", err, n)
		}
	})

	t.Run("failed change after a complete one is the error naming the failed setting", func(t *testing.T) {
		cause := fmt.Errorf("update repository owner/repo: %w", observation.ErrForbidden)
		records := []changeRecord{
			completedRecord(deleteBranchOnMergeChange()),
			{change: allowAutoMergeChange(), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: cause})}},
		}
		err := changesError(records, target)
		if !errors.Is(err, observation.ErrForbidden) {
			t.Errorf("changesError() = %v, want it to wrap %v", err, observation.ErrForbidden)
		}
		if err == nil || !strings.Contains(err.Error(), string(setting.AllowAutoMerge)) {
			t.Errorf("changesError() = %v, want it to name %q", err, setting.AllowAutoMerge)
		}
	})

	t.Run("failed change of two updates without a cause names both settings", func(t *testing.T) {
		records := []changeRecord{toSelectedMismatchRecord(setting.AllowedActions,
			started(github.UpdateSucceeded), operationRecord{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))})}
		err := changesError(records, target)
		want := "actions.permissions.allowed_actions + actions.permissions.selected_actions"
		if err == nil || !strings.Contains(err.Error(), "owner/repo") || !strings.Contains(err.Error(), want) {
			t.Errorf("changesError() = %v, want an error containing the target and %q", err, want)
		}
	})

	t.Run("stopped change after a failed one adds no error", func(t *testing.T) {
		cause := fmt.Errorf("update repository owner/repo: %w", observation.ErrForbidden)
		records := []changeRecord{
			{change: deleteBranchOnMergeChange(), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: cause})}},
			{change: allowAutoMergeChange()},
		}
		err := changesError(records, target)
		if !errors.Is(err, observation.ErrForbidden) {
			t.Errorf("changesError() = %v, want it to wrap %v", err, observation.ErrForbidden)
		}
		if err == nil || strings.Contains(err.Error(), string(setting.AllowAutoMerge)) {
			t.Errorf("changesError() = %v, want it not to name the stopped %q", err, setting.AllowAutoMerge)
		}
	})
}

//trace:checks FR-013
func TestPossibleCause(t *testing.T) {
	// 原因の候補を添える設定と条件を確かめる。更新操作の成否が不明なときに添えないことは表示仕様に従う。
	const autoMerge = "auto-merge is not available for private repositories on GitHub Free, where GitHub may accept the update without applying it"
	const wiki = "wikis are not available for private repositories on GitHub Free, where GitHub may accept the update without applying it"
	const recreated = "a workflow that references the environment may have run after the deletion, where GitHub creates an environment of the same name"
	const setupRun = "GitHub may not have finished the code scanning default setup run, after which it applies the change"
	succeeded := []operationRecord{{precondition: heldPrecondition(), update: github.UpdateSucceeded}}
	// defaultSetupChange は、keys の Default setup の設定を一つの更新操作でまとめて送る論理的な設定変更。期待値は不一致の判定に使わないため、どれも状態の値にする。
	defaultSetupChange := func(keys ...setting.Key) changeplan.LogicalChange {
		var desired []configuration.ManagedSetting
		for _, key := range keys {
			desired = append(desired, configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(key), Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)})
		}
		return changeplan.LogicalChange{ManagedSettings: desired, Operations: []changeplan.UpdateOperation{{Kind: changeplan.DefaultSetupUpdate, Unit: desired[0].Unit, Settings: desired}}}
	}
	enableWiki := singleUpdate(setting.HasWiki, setting.BoolValue(true), basesOf(setting.HasWiki, setting.BoolValue(false)))
	deletion := environmentDeletionChange(t, "production", deletableEnvironment(7, "production"))
	cases := []struct {
		name   string
		record changeRecord
		want   string
	}{
		{
			name:   "allow_auto_merge mismatch after a successful update has the auto-merge cause",
			record: mismatchedRecord(allowAutoMergeChange(), succeeded...),
			want:   autoMerge,
		},
		{
			name:   "allow_auto_merge false mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.AllowAutoMerge, setting.BoolValue(false), basesOf(setting.AllowAutoMerge, setting.BoolValue(true))), succeeded...),
			want:   "",
		},
		{
			name:   "has_wiki true mismatch after a successful update has the wiki cause",
			record: mismatchedRecord(enableWiki, succeeded...),
			want:   wiki,
		},
		{
			// GitHub Free の非公開リポジトリで Wiki を利用できないことでは、false にする更新の不一致を説明できない
			name:   "has_wiki false mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.HasWiki, setting.BoolValue(false), basesOf(setting.HasWiki, setting.BoolValue(true))), succeeded...),
			want:   "",
		},
		{
			name:   "has_issues true mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.HasIssues, setting.BoolValue(true), basesOf(setting.HasIssues, setting.BoolValue(false))), succeeded...),
			want:   "",
		},
		{
			name:   "mismatch of another setting has no possible cause",
			record: mismatchedRecord(deleteBranchOnMergeChange(), succeeded...),
			want:   "",
		},
		{
			name:   "environment found after a successful deletion has the recreation cause",
			record: mismatchedRecord(deletion, succeeded...),
			want:   recreated,
		},
		{
			// ワークフローが作るのは Environment だけで、ほかのリポジトリリソースの削除の不一致は説明できない
			name:   "ruleset found after a successful deletion has no possible cause",
			record: mismatchedRecord(rulesetDeletionChange(t, "protect"), succeeded...),
			want:   "",
		},
		{
			// 作成のあとに存在しないことは、ワークフローが Environment を作ることでは説明できない
			name:   "environment creation mismatch has no possible cause",
			record: mismatchedRecord(creationChange(t, "production"), succeeded...),
			want:   "",
		},
		{
			name: "environment deletion not confirmed after a successful update has no possible cause",
			record: changeRecord{
				change: deletion, operations: succeeded,
				confirmation: confirmationUnavailable(deletion.ManagedSettings[0].Unit, observation.UnverifiableExistenceUnknown, deletion.ManagedSettings[0].Desired),
			},
			want: "",
		},
		{
			name: "default setup mismatch of a setting under the state has the setup run cause",
			record: changeRecord{
				change: defaultSetupChange(setting.DefaultSetupState, setting.DefaultSetupQuerySuite), operations: succeeded,
				confirmation: confirmationMismatched([]setting.Unit{setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite)}),
			},
			want: setupRun,
		},
		{
			// 状態は構成の途中でも直後に反映されるため、状態だけの不一致は構成の検証の実行では説明できない
			name: "default setup mismatch of the state alone has no possible cause",
			record: changeRecord{
				change: defaultSetupChange(setting.DefaultSetupState, setting.DefaultSetupQuerySuite), operations: succeeded,
				confirmation: confirmationMismatched([]setting.Unit{setting.RepositorySettingUnit(setting.DefaultSetupState)}),
			},
			want: "",
		},
		{
			name:   "mismatch after an unknown outcome has no possible cause",
			record: mismatchedRecord(enableWiki, operationRecord{precondition: heldPrecondition(), update: github.UpdateUnknown}),
			want:   "",
		},
		{
			name:   "unconfirmed state after a successful update has no possible cause",
			record: changeRecord{change: allowAutoMergeChange(), operations: succeeded, confirmation: confirmationObservationFailed(executionFailure{err: observation.ErrUnexpectedResponse})},
			want:   "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := possibleCause(tc.record); got != tc.want {
				t.Errorf("possibleCause() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNotAttemptedReason_StartedUpdatePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("notAttemptedReason() did not panic for a record whose precondition holds")
		}
	}()
	notAttemptedReason(changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{{precondition: heldPrecondition()}}})
}

// TestObservationFailureText は、変更前提と期待状態を確かめられなかった原因を、読み取りの失敗、中断、アーカイブに分けて示す規則を確かめる。
//
//trace:checks QR-002
func TestObservationFailureText(t *testing.T) {
	cases := []struct {
		name    string
		failure executionFailure
		want    string
	}{
		{name: "failed read is shown as a read failure", failure: executionFailure{err: observation.ErrNotFound}, want: "not confirmed (read failed)"},
		// 中断で終わった要求は通信の失敗も包むため、利用者が止めた実行を読み取りの失敗と示さない
		{name: "interruption is shown as an interruption", failure: executionFailure{err: context.Canceled, interrupted: true}, want: "not confirmed (interrupted)"},
		// 観測は対象を名指してアーカイブ済みの error を包む。読み取りは成功しているため、読み取りの失敗と示さない
		{name: "archived repository is shown as archived", failure: executionFailure{err: fmt.Errorf("repository owner/repo: %w", observation.ErrArchivedRepository)}, want: "not confirmed (the repository is archived)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observationFailureText(tc.failure); got != tc.want {
				t.Errorf("observationFailureText() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestWriteChangeReport_SingleChange は、論理的な設定変更が1件のとき、リポジトリの行に結果と理由を書く表示を確かめる。
//
//trace:checks FR-013 QR-002
func TestWriteChangeReport_SingleChange(t *testing.T) {
	target := mustReference(t, "owner/repo")
	change := allowAutoMergeChange()
	outside := []unexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)}
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name   string
		record changeRecord
		want   string
	}{
		{
			name:   "complete",
			record: completedRecord(change),
			want:   "  owner/repo: completed\n\nApply complete.\nRepositories completed: 1\n",
		},
		{
			name:   "not attempted because the repository ID differs",
			record: changeRecord{change: change, operations: []operationRecord{{precondition: identityMismatchedPrecondition()}}},
			want:   "  owner/repo: not attempted\n    Precondition: repository ID differs from the approved repository\n",
		},
		{
			name:   "not attempted because the current value changed",
			record: changeRecord{change: change, operations: []operationRecord{{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))}}},
			want:   "  owner/repo: not attempted\n    Precondition: general.allow_auto_merge changed since approval\n",
		},
		{
			name:   "not attempted because the value shown as a side effect changed names that setting rather than allowed_actions",
			record: changeRecord{change: selectedToAllChange(), operations: []operationRecord{{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.SelectedActions))}}},
			want:   "  owner/repo: not attempted\n    Precondition: actions.permissions.selected_actions changed since approval\n",
		},
		{
			name:   "not attempted because the declared branch no longer exists names the branch rather than the default branch",
			record: changeRecord{change: defaultBranchChange("main", "release/v1"), operations: []operationRecord{{precondition: declaredBranchAbsentPrecondition()}}},
			want:   "  owner/repo: not attempted\n    Precondition: branch \"release/v1\" does not exist on GitHub\n",
		},
		{
			// Precondition: が更新直前の失敗を読むことを確かめる
			name:   "unconfirmed precondition shows the cause of the failure before the update",
			record: changeRecord{change: change, operations: []operationRecord{unconfirmed(executionFailure{err: context.Canceled, interrupted: true})}},
			want:   "  owner/repo: not attempted\n    Precondition: not confirmed (interrupted)\n",
		},
		{
			name:   "rejected update has no note",
			record: changeRecord{change: change, operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: observation.ErrForbidden})}},
			want:   "  owner/repo: failed\n    Update request: rejected\n    Desired state: not checked\n",
		},
		{
			name:   "unknown outcome with a matching state",
			record: changeRecord{change: change, operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateUnknown}}, confirmation: confirmationMatched()},
			want: "  owner/repo: failed\n    Update request: unknown\n" +
				"    Desired state: matches (update outcome still unknown)\n\nNote: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			// Desired state: が更新後の失敗を読むことを確かめる
			name: "unconfirmed state after a success shows the cause of the failure after the update",
			record: changeRecord{
				change: change, operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateSucceeded}},
				confirmation: confirmationObservationFailed(executionFailure{err: fmt.Errorf("repository owner/repo: %w", observation.ErrArchivedRepository)}),
			},
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not confirmed (the repository is archived)\n\n" +
				rollbackNote,
		},
		{
			name:   "success with a changed repository ID",
			record: changeRecord{change: change, operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateSucceeded}}, confirmation: confirmationIdentityMismatch()},
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not confirmed (repository ID changed)\n\n" +
				rollbackNote,
		},
		{
			name: "success with an unavailable desired value shows that the declaration is not in effect with the reason",
			record: changeRecord{
				change: allowedActionsChange(), operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateSucceeded}},
				confirmation: confirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UpperSettingState(setting.ActionsEnabled), allowedActionsChange().ManagedSettings[0].Desired),
			},
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not in effect (GitHub Actions is disabled)\n\n" +
				rollbackNote,
		},
		{
			name:   "success with a mismatch shows the possible cause after the desired state",
			record: mismatchedRecord(change, operationRecord{precondition: heldPrecondition(), update: github.UpdateSucceeded}),
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: does not match\n" +
				"    Possible cause: auto-merge is not available for private repositories on GitHub Free, where GitHub may accept the update without applying it\n\n" +
				rollbackNote,
		},
		{
			name: "other setting change",
			record: changeRecord{
				change: change, operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateSucceeded}}, confirmation: confirmationMatched(), unexpectedOutsideChanges: outside,
			},
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: matches\n" +
				"    Other settings: general.delete_branch_on_merge changed false -> true (cause not determined)\n\n" +
				rollbackNote,
		},
		{
			name: "other setting change with permission level values",
			record: changeRecord{
				change: canApprovePullRequestReviewsChange(), operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateSucceeded}}, confirmation: confirmationMatched(),
				unexpectedOutsideChanges: []unexpectedOutsideChange{outsideChange(
					setting.RepositorySettingUnit(setting.DefaultWorkflowPermissions),
					observedOutside(setting.PermissionLevelValue(setting.PermissionRead)),
					observedOutside(setting.PermissionLevelValue(setting.PermissionWrite)),
				)},
			},
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: matches\n" +
				"    Other settings: actions.workflow_permissions.default_workflow_permissions changed read -> write (cause not determined)\n\n" +
				rollbackNote,
		},
		{
			// 完了済みの操作と未開始の操作を示す。未実行にしない
			name: "second update not started because the policy is not the value expected after the first",
			record: toSelectedMismatchRecord(setting.AllowedActions,
				started(github.UpdateSucceeded), operationRecord{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))}),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: actions.permissions.allowed_actions is not the value expected after the preceding update\n" +
				"    Desired state: does not match (actions.permissions.allowed_actions)\n\n" + rollbackNote,
		},
		{
			name: "second update not started because the read before it failed",
			record: changeRecord{
				change: toSelectedChange(), operations: []operationRecord{started(github.UpdateSucceeded), unconfirmed(executionFailure{err: observation.ErrNotFound})},
				confirmation: confirmationMismatched([]setting.Unit{setting.RepositorySettingUnit(setting.SelectedActions)}),
			},
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: not confirmed (read failed)\n    Desired state: does not match (actions.permissions.selected_actions)\n\n" + rollbackNote,
		},
		{
			// 宣言した3項目が GitHub の戻す値と同じなら、後続を開始しなくても一致を観測し得る。必要な更新操作の成功を確認していないため failed のまま
			name: "second update not started with a matching state stays failed",
			record: changeRecord{
				change: toSelectedChange(), operations: []operationRecord{started(github.UpdateSucceeded), unconfirmed(executionFailure{err: observation.ErrNotFound})},
				confirmation: confirmationMatched(),
			},
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: not confirmed (read failed)\n    Desired state: matches\n\n" + rollbackNote,
		},
		{
			// 後続の更新操作の Precondition: が、先頭ではなくその更新操作の失敗を読むことを確かめる
			name: "second update not started because of an interruption shows the interruption of the read before it",
			record: changeRecord{
				change: toSelectedChange(), operations: []operationRecord{started(github.UpdateSucceeded), unconfirmed(executionFailure{err: context.Canceled, interrupted: true})},
				confirmation: confirmationObservationFailed(executionFailure{err: context.Canceled, interrupted: true}),
			},
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: not confirmed (interrupted)\n    Desired state: not confirmed (interrupted)\n\n" + rollbackNote,
		},
		{
			name:   "rejected first update shows the second not started without a precondition and without a note",
			record: toSelectedRecord(desiredStateConfirmation{}, started(github.UpdateRejected)),
			want:   "  owner/repo: failed\n" + updateRequestRows("rejected", "not started") + "    Desired state: not checked\n",
		},
		{
			name:   "rejected second update after the first succeeded has the rollback note",
			record: toSelectedMismatchRecord(setting.SelectedActions, started(github.UpdateSucceeded), started(github.UpdateRejected)),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "rejected") +
				"    Desired state: does not match (actions.permissions.selected_actions)\n\n" + rollbackNote,
		},
		{
			name:   "unknown first update has the retry note",
			record: toSelectedMismatchRecord(setting.AllowedActions, started(github.UpdateUnknown)),
			want: "  owner/repo: failed\n" + updateRequestRows("unknown", "not started") + "    Desired state: does not match (actions.permissions.allowed_actions)\n\n" +
				"Note: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			name:   "unknown second update after the first succeeded has the retry note",
			record: toSelectedRecord(confirmationMatched(), started(github.UpdateSucceeded), started(github.UpdateUnknown)),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "unknown") +
				"    Desired state: matches (update outcome still unknown)\n\nNote: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			name:   "both updates succeeded with a mismatch shows both update requests",
			record: toSelectedMismatchRecord(setting.SelectedActions, started(github.UpdateSucceeded), started(github.UpdateSucceeded)),
			want:   "  owner/repo: failed\n" + updateRequestRows("succeeded", "succeeded") + "    Desired state: does not match (actions.permissions.selected_actions)\n\n" + rollbackNote,
		},
		{
			name:   "first precondition of two updates not holding is not attempted without update requests",
			record: toSelectedRecord(desiredStateConfirmation{}, operationRecord{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))}),
			want:   "  owner/repo: not attempted\n    Precondition: actions.permissions.allowed_actions changed since approval\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeChangeReport(&out, []repositoryRecord{{target: target, changes: []changeRecord{tc.record}}}); err != nil {
				t.Fatalf("writeChangeReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}

	t.Run("write failure is returned", func(t *testing.T) {
		err := writeChangeReport(failingWriter{}, []repositoryRecord{{target: target, changes: []changeRecord{completedRecord(change)}}})
		if !errors.Is(err, errWrite) {
			t.Errorf("writeChangeReport() error = %v, want %v", err, errWrite)
		}
	})
}

// TestWriteChangeReport_MultipleChanges は、論理的な設定変更が2件以上のときの集約規則と注記の規則を確かめる。
//
//trace:checks FR-013 INV-005 QR-002
func TestWriteChangeReport_MultipleChanges(t *testing.T) {
	target := mustReference(t, "owner/repo")
	stopped := changeRecord{change: allowAutoMergeChange()}
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name    string
		records []changeRecord
		want    string
	}{
		{
			name:    "all complete are reported as the repository completed",
			records: []changeRecord{completedRecord(deleteBranchOnMergeChange()), completedRecord(allowAutoMergeChange())},
			want:    "  owner/repo: completed\n\nApply complete.\nRepositories completed: 1\n",
		},
		{
			name: "complete then failed shows each setting without a repository result and the rollback note",
			records: []changeRecord{
				completedRecord(deleteBranchOnMergeChange()),
				{change: allowAutoMergeChange(), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: observation.ErrForbidden})}},
			},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: completed\n" +
				"    general.allow_auto_merge: failed\n      Update request: rejected\n      Desired state: not checked\n\n" +
				rollbackNote,
		},
		{
			name: "failed then stopped shows the stop reason",
			records: []changeRecord{
				{
					change: deleteBranchOnMergeChange(), operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateSucceeded}}, confirmation: confirmationMatched(),
					unexpectedOutsideChanges: []unexpectedOutsideChange{boolOutsideChange(setting.AllowAutoMerge, false, true)},
				},
				stopped,
			},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: failed\n" +
				"      Update request: succeeded\n" +
				"      Desired state: matches\n" +
				"      Other settings: general.allow_auto_merge changed false -> true (cause not determined)\n" +
				"    general.allow_auto_merge: not attempted\n" +
				"      Stopped: a preceding change did not complete\n" +
				"\n" +
				rollbackNote,
		},
		{
			name:    "precondition failure then stopped has no note because no update started",
			records: []changeRecord{{change: deleteBranchOnMergeChange(), operations: []operationRecord{{precondition: identityMismatchedPrecondition()}}}, stopped},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: not attempted\n      Precondition: repository ID differs from the approved repository\n" +
				"    general.allow_auto_merge: not attempted\n      Stopped: a preceding change did not complete\n",
		},
		{
			name:    "complete then precondition failure has the rollback note",
			records: []changeRecord{completedRecord(deleteBranchOnMergeChange()), {change: allowAutoMergeChange(), operations: []operationRecord{{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))}}}},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: completed\n" +
				"    general.allow_auto_merge: not attempted\n      Precondition: general.allow_auto_merge changed since approval\n\n" +
				rollbackNote,
		},
		{
			name: "complete then unknown outcome has the retry note",
			records: []changeRecord{
				completedRecord(deleteBranchOnMergeChange()),
				{change: allowAutoMergeChange(), operations: []operationRecord{{precondition: heldPrecondition(), update: github.UpdateUnknown}}, confirmation: confirmationMatched()},
			},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: completed\n" +
				"    general.allow_auto_merge: failed\n      Update request: unknown\n" +
				"      Desired state: matches (update outcome still unknown)\n\n" +
				"Note: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			// 変更結果を二つの管理設定の行に分けず、論理的な設定変更の全体について一つ示す
			name: "change of two updates is shown as one change named by both settings",
			records: []changeRecord{
				completedRecord(allowAutoMergeChange()),
				toSelectedMismatchRecord(setting.SelectedActions, started(github.UpdateSucceeded), started(github.UpdateRejected)),
				{change: defaultWorkflowPermissionsChange()},
			},
			want: "  owner/repo\n" +
				"    general.allow_auto_merge: completed\n" +
				"    actions.permissions.allowed_actions + actions.permissions.selected_actions: failed\n" +
				"      Update request (actions.permissions.allowed_actions): succeeded\n" +
				"      Update request (actions.permissions.selected_actions): rejected\n" +
				"      Desired state: does not match (actions.permissions.selected_actions)\n" +
				"    actions.workflow_permissions.default_workflow_permissions: not attempted\n" +
				"      Stopped: a preceding change did not complete\n\n" +
				rollbackNote,
		},
		{
			name: "change of two updates stopped by a preceding change shows the stop reason and no note after a rejection only",
			records: []changeRecord{
				{change: allowAutoMergeChange(), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: observation.ErrForbidden})}},
				{change: toSelectedChange()},
			},
			want: "  owner/repo\n" +
				"    general.allow_auto_merge: failed\n      Update request: rejected\n      Desired state: not checked\n" +
				"    actions.permissions.allowed_actions + actions.permissions.selected_actions: not attempted\n" +
				"      Stopped: a preceding change did not complete\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeChangeReport(&out, []repositoryRecord{{target: target, changes: tc.records}}); err != nil {
				t.Fatalf("writeChangeReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteChangeReport_Repositories は、選択したすべての対象リポジトリを宣言順に示す規則、変更不要と停止の行、
// Apply complete. の条件と数え方、対象リポジトリをまたぐ注記の判定を、表示仕様の apply に照らして確かめる。
//
//trace:checks FR-013 INV-005 QR-002
func TestWriteChangeReport_Repositories(t *testing.T) {
	a, b, c := mustReference(t, "example/project-a"), mustReference(t, "example/project-b"), mustReference(t, "example/project-c")
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
	const stoppedByRepository = "    Stopped: a preceding repository did not complete\n"
	mismatched := mismatchedRecord(deleteBranchOnMergeChange(), started(github.UpdateSucceeded))
	rejected := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: observation.ErrForbidden})}}
	valueChanged := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))}}}
	stoppedAutoMerge := changeRecord{change: allowAutoMergeChange()}
	stoppedBranch := changeRecord{change: deleteBranchOnMergeChange()}

	cases := []struct {
		name    string
		records []repositoryRecord
		want    string
	}{
		{
			name: "complete, no change needed and complete report two repositories completed",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{completedRecord(allowAutoMergeChange())}},
				{target: b},
				{target: c, changes: []changeRecord{completedRecord(defaultWorkflowPermissionsChange())}},
			},
			want: "  example/project-a: completed\n  example/project-b: no change needed\n  example/project-c: completed\n\n" +
				"Apply complete.\nRepositories completed: 2\n",
		},
		{
			name: "no change needed after a failure stays no change needed and the repository after it is stopped",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{mismatched}},
				{target: b},
				{target: c, changes: []changeRecord{stoppedAutoMerge}},
			},
			want: "  example/project-a: failed\n    Update request: succeeded\n    Desired state: does not match\n" +
				"  example/project-b: no change needed\n" +
				"  example/project-c: not attempted\n" + stoppedByRepository + "\n" +
				rollbackNote,
		},
		{
			// 最後の対象リポジトリだけで Apply complete. を判定する実装を失敗させる
			name: "failure followed only by no change needed is not reported as apply complete",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{mismatched}},
				{target: b},
			},
			want: "  example/project-a: failed\n    Update request: succeeded\n    Desired state: does not match\n" +
				"  example/project-b: no change needed\n\n" +
				rollbackNote,
		},
		{
			name: "stopped repository with two changes is shown as one line with the reason",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{rejected}},
				{target: b, changes: []changeRecord{stoppedBranch, stoppedAutoMerge}},
			},
			want: "  example/project-a: failed\n    Update request: rejected\n    Desired state: not checked\n" +
				"  example/project-b: not attempted\n" + stoppedByRepository,
		},
		{
			name: "stop by a preceding change and by a preceding repository are worded differently",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{{change: deleteBranchOnMergeChange(), operations: []operationRecord{started(github.UpdateRejected)}}, stoppedAutoMerge}},
				{target: b, changes: []changeRecord{stoppedAutoMerge}},
			},
			want: "  example/project-a\n" +
				"    general.delete_branch_on_merge: failed\n      Update request: rejected\n      Desired state: not checked\n" +
				"    general.allow_auto_merge: not attempted\n      Stopped: a preceding change did not complete\n" +
				"  example/project-b: not attempted\n" + stoppedByRepository,
		},
		{
			name: "complete, failed and stopped is not reported as apply complete",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{completedRecord(allowAutoMergeChange())}},
				{target: b, changes: []changeRecord{rejected}},
				{target: c, changes: []changeRecord{stoppedAutoMerge}},
			},
			want: "  example/project-a: completed\n" +
				"  example/project-b: failed\n    Update request: rejected\n    Desired state: not checked\n" +
				"  example/project-c: not attempted\n" + stoppedByRepository + "\n" +
				rollbackNote,
		},
		{
			// 完了以外を含む対象リポジトリは更新を開始していないが、先に完了した対象リポジトリの変更が残る
			name: "precondition failure after a completed repository has the rollback note",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{completedRecord(allowAutoMergeChange())}},
				{target: b, changes: []changeRecord{valueChanged}},
				{target: c, changes: []changeRecord{stoppedAutoMerge}},
			},
			want: "  example/project-a: completed\n" +
				"  example/project-b: not attempted\n    Precondition: general.allow_auto_merge changed since approval\n" +
				"  example/project-c: not attempted\n" + stoppedByRepository + "\n" +
				rollbackNote,
		},
		{
			name: "precondition failure in the first repository then a stopped one has no note because no update started",
			records: []repositoryRecord{
				{target: a, changes: []changeRecord{valueChanged}},
				{target: b, changes: []changeRecord{stoppedAutoMerge}},
			},
			want: "  example/project-a: not attempted\n    Precondition: general.allow_auto_merge changed since approval\n" +
				"  example/project-b: not attempted\n" + stoppedByRepository,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeChangeReport(&out, tc.records); err != nil {
				t.Fatalf("writeChangeReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteChangeReport_InternalError は、reco の不具合で止まった論理的な設定変更に Internal error: の行を添え、
// 変更結果を組み立てられない対象リポジトリがあっても、ほかの対象リポジトリの結果と注記を書き切ることを確かめる (表示仕様の Internal error: の行)。
//
//trace:checks INV-005
func TestWriteChangeReport_InternalError(t *testing.T) {
	a, b := mustReference(t, "example/project-a"), mustReference(t, "example/project-b")
	const stoppedLine = "    Internal error: reco stopped this change because of a bug in reco; the error output shows the details\n"
	internal := errors.New("internal error: broken")

	t.Run("internal error before any update is not attempted without a stopped line", func(t *testing.T) {
		records := []repositoryRecord{{target: a, changes: []changeRecord{{change: allowAutoMergeChange(), internalError: internal}}}}
		var out bytes.Buffer
		if err := writeChangeReport(&out, records); err != nil {
			t.Fatalf("writeChangeReport() error = %v", err)
		}
		if want := "  example/project-a: not attempted\n" + stoppedLine; out.String() != want {
			t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), want)
		}
	})

	t.Run("internal error while sending shows the update as unknown and the retry note", func(t *testing.T) {
		records := []repositoryRecord{{target: a, changes: []changeRecord{{change: allowAutoMergeChange(), operations: []operationRecord{started(github.UpdateUnknown)}, internalError: internal}}}}
		var out bytes.Buffer
		if err := writeChangeReport(&out, records); err != nil {
			t.Fatalf("writeChangeReport() error = %v", err)
		}
		want := "  example/project-a: failed\n    Update request: unknown\n    Desired state: not checked\n" + stoppedLine + "\n" +
			"Note: No automatic retry was performed. Run reco plan to see the remaining changes.\n"
		if out.String() != want {
			t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), want)
		}
	})

	// 観測が作らない、観測不能の理由と管理設定の組は、変更結果の組み立てを止める
	t.Run("repository whose result cannot be built is replaced by the internal error line and the others are still written", func(t *testing.T) {
		broken := toSelectedRecord(confirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UnverifiableExistenceUnknown, toSelectedChange().ManagedSettings[0].Desired), started(github.UpdateSucceeded), started(github.UpdateSucceeded))
		records := []repositoryRecord{
			{target: a, changes: []changeRecord{completedRecord(allowAutoMergeChange())}},
			{target: b, changes: []changeRecord{broken}},
		}
		var out bytes.Buffer
		err := writeChangeReport(&out, records)
		if err == nil || !strings.Contains(err.Error(), b.String()) {
			t.Errorf("writeChangeReport() error = %v, want an error naming %s", err, b)
		}
		want := "  example/project-a: completed\n" +
			"  example/project-b\n    Internal error: reco could not show this result because of a bug in reco; the error output shows the details\n\n" +
			"Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
		if out.String() != want {
			t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), want)
		}
	})
}

// TestRepositoriesError は、宣言順で最初の完了以外の変更結果だけを error にし、停止した対象リポジトリの error を足さない規則を確かめる。
//
//trace:checks FR-013 INV-005
func TestRepositoriesError(t *testing.T) {
	first, second, third := mustReference(t, "owner/first"), mustReference(t, "owner/second"), mustReference(t, "owner/third")
	rejected := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: observation.ErrForbidden})}}
	valueChanged := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{{precondition: changedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))}}}

	t.Run("complete and no change needed have no error", func(t *testing.T) {
		records := []repositoryRecord{{target: first, changes: []changeRecord{completedRecord(allowAutoMergeChange())}}, {target: second}}
		if err := repositoriesError(records); err != nil {
			t.Errorf("repositoriesError() = %v, want nil", err)
		}
	})

	t.Run("failure after no change needed wraps its cause and does not name the stopped repository", func(t *testing.T) {
		records := []repositoryRecord{
			{target: first},
			{target: second, changes: []changeRecord{rejected}},
			{target: third, changes: []changeRecord{{change: deleteBranchOnMergeChange()}}},
		}
		err := repositoriesError(records)
		if !errors.Is(err, observation.ErrForbidden) {
			t.Errorf("repositoriesError() = %v, want it to wrap %v", err, observation.ErrForbidden)
		}
		if err == nil || !strings.Contains(err.Error(), string(setting.AllowAutoMerge)) {
			t.Errorf("repositoriesError() = %v, want it to name %q", err, setting.AllowAutoMerge)
		}
		if err != nil && strings.Contains(err.Error(), string(setting.DeleteBranchOnMerge)) {
			t.Errorf("repositoriesError() = %v, want it not to name the stopped %q", err, setting.DeleteBranchOnMerge)
		}
	})

	t.Run("internal error without a cause is wrapped", func(t *testing.T) {
		internal := errors.New("internal error: broken")
		records := []repositoryRecord{{target: first, changes: []changeRecord{{change: allowAutoMergeChange(), internalError: internal}}}}
		if err := repositoriesError(records); !errors.Is(err, internal) {
			t.Errorf("repositoriesError() = %v, want it to wrap %v", err, internal)
		}
	})

	// 観測が作らない、観測不能の理由と管理設定の組は、error の文言を組み立てる途中で止まる
	t.Run("record whose error cannot be built returns an error instead of stopping", func(t *testing.T) {
		broken := toSelectedRecord(confirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UnverifiableExistenceUnknown, toSelectedChange().ManagedSettings[0].Desired), started(github.UpdateSucceeded), started(github.UpdateSucceeded))
		records := []repositoryRecord{{target: first, changes: []changeRecord{broken}}}
		if err := repositoriesError(records); err == nil {
			t.Error("repositoriesError() = nil, want an error")
		}
	})

	t.Run("precondition failure without a cause names its own repository", func(t *testing.T) {
		records := []repositoryRecord{
			{target: first, changes: []changeRecord{completedRecord(allowAutoMergeChange())}},
			{target: second, changes: []changeRecord{valueChanged}},
		}
		err := repositoriesError(records)
		if err == nil || !strings.Contains(err.Error(), second.String()) || strings.Contains(err.Error(), first.String()) {
			t.Errorf("repositoriesError() = %v, want an error naming %s and not %s", err, second, first)
		}
	})
}

// toSelectedRecord は、toSelectedChange の更新操作の記録が operations の記録。
func toSelectedRecord(confirmation desiredStateConfirmation, operations ...operationRecord) changeRecord {
	return changeRecord{change: toSelectedChange(), operations: operations, confirmation: confirmation}
}

// toSelectedMismatchRecord は、toSelectedChange の更新操作の記録が operations で、期待状態のうち mismatched だけが一致しなかった記録。
func toSelectedMismatchRecord(mismatched setting.Key, operations ...operationRecord) changeRecord {
	return toSelectedRecord(confirmationMismatched([]setting.Unit{setting.RepositorySettingUnit(mismatched)}), operations...)
}

// mismatchedRecord は、change の更新操作の記録が operations で、期待状態のどの管理設定も一致しなかった記録。
func mismatchedRecord(change changeplan.LogicalChange, operations ...operationRecord) changeRecord {
	return changeRecord{change: change, operations: operations, confirmation: confirmationMismatched(change.Units())}
}

// updateRequestRows は、toSelectedChange の2つの更新操作の結果を、リポジトリの行の下の字下げで示す行。
func updateRequestRows(first, second string) string {
	return "    Update request (actions.permissions.allowed_actions): " + first + "\n" +
		"    Update request (actions.permissions.selected_actions): " + second + "\n"
}

// TestWriteChangeReport_Environments は、Environment の作成と方式の変更の変更結果の表示を確かめる。
//
//trace:checks FR-013 QR-002
func TestWriteChangeReport_Environments(t *testing.T) {
	target := mustReference(t, "owner/repo")
	creation := creationWithModeChange(t, "production", setting.DeploymentBranchPolicyProtectedBranches)
	staging := modeChange(t, "staging", observedEnvironment(7, "Staging", setting.DeploymentBranchPolicyAll), setting.DeploymentBranchPolicyProtectedBranches)
	succeeded := []operationRecord{started(github.UpdateSucceeded)}
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name    string
		records []changeRecord
		want    string
	}{
		{
			name: "creation with an environment created since approval names the environment",
			records: []changeRecord{{change: creation, operations: []operationRecord{{
				precondition: changedPrecondition(setting.EnvironmentUnit(mustEnvironmentName(t, "production"))),
			}}}},
			want: "  owner/repo: not attempted\n    Precondition: environments.production changed since approval\n",
		},
		{
			name: "mode change with only the mode changed names the mode",
			records: []changeRecord{{change: staging, operations: []operationRecord{{
				precondition: changedPrecondition(setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "staging"))),
			}}}},
			want: "  owner/repo: not attempted\n    Precondition: environments.staging.deployment_branch_policy changed since approval\n",
		},
		{
			name: "creation completed and a mode change with a changed protection are named by the declared spelling",
			records: []changeRecord{
				completedRecord(creation),
				{
					change: staging, operations: succeeded, confirmation: confirmationMatched(),
					unexpectedOutsideChanges: []unexpectedOutsideChange{waitTimerOutsideChange(t, "staging", 30, 0)},
				},
			},
			want: "  owner/repo\n" +
				"    environments.production + environments.production.deployment_branch_policy: completed\n" +
				"    environments.staging.deployment_branch_policy: failed\n" +
				"      Update request: succeeded\n" +
				"      Desired state: matches\n" +
				"      Other settings: environments.staging.wait_timer changed 30 minutes -> 0 minutes (cause not determined)\n\n" +
				rollbackNote,
		},
		{
			name:    "mode change of an environment absent after the update is not in effect",
			records: []changeRecord{{change: staging, operations: succeeded, confirmation: confirmationUnavailable(staging.ManagedSettings[0].Unit, observation.ParentExistence(setting.EnvironmentResource), staging.ManagedSettings[0].Desired)}},
			want:    "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not in effect (the environment does not exist)\n\n" + rollbackNote,
		},
		{
			name:    "creation whose existence cannot be determined after the update is not confirmed",
			records: []changeRecord{{change: creation, operations: succeeded, confirmation: confirmationUnavailable(creation.ManagedSettings[0].Unit, observation.UnverifiableExistenceUnknown, creation.ManagedSettings[0].Desired)}},
			want:    "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not confirmed (environment existence unknown)\n\n" + rollbackNote,
		},
		{
			name:    "creation absent after the update does not match",
			records: []changeRecord{mismatchedRecord(creationChange(t, "production"), succeeded...)},
			want:    "  owner/repo: failed\n    Update request: succeeded\n    Desired state: does not match\n\n" + rollbackNote,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeChangeReport(&out, []repositoryRecord{{target: target, changes: tc.records}}); err != nil {
				t.Fatalf("writeChangeReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteChangeReport_DeploymentPatterns は、個別パターンを一つずつ取り除き、加える論理的な設定変更の変更結果の表示を確かめる。
//
//trace:checks FR-013 QR-002
func TestWriteChangeReport_DeploymentPatterns(t *testing.T) {
	target := mustReference(t, "owner/repo")
	main, release, version := branchPattern("main"), branchPattern("release/*"), tagPattern("v*")
	approvedAll := observedEnvironment(7, "production", setting.DeploymentBranchPolicyAll)
	existence := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	policy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "production"))
	succeeded := started(github.UpdateSucceeded)
	changed := func(unit setting.Unit) operationRecord {
		return operationRecord{precondition: changedPrecondition(unit)}
	}
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name    string
		records []changeRecord
		want    string
	}{
		{
			name: "addition rejected after the mode update shows each addition with a different outcome on its own line",
			records: []changeRecord{{
				change:       deploymentPatternsChange(t, "production", approvedAll, selectedPolicy(main, release, version)),
				operations:   []operationRecord{succeeded, succeeded, started(github.UpdateRejected)},
				confirmation: confirmationMismatched([]setting.Unit{policy}),
			}},
			want: "  owner/repo: failed\n" +
				"    Update request (environments.production.deployment_branch_policy): succeeded\n" +
				"    Update request (patterns to add [branch \"main\"]): succeeded\n" +
				"    Update request (patterns to add [branch \"release/*\"]): rejected\n" +
				"    Update request (patterns to add [tag \"v*\"]): not started\n" +
				"    Desired state: does not match\n\n" + rollbackNote,
		},
		{
			name: "additions not started after removals show one line for each direction and the precondition after the additions",
			records: []changeRecord{{
				change: deploymentPatternsChange(t, "production",
					selectedEnvironment(7, "production", []setting.DeploymentPattern{branchPattern("feature/*"), branchPattern("old/*")}, 11, 12), selectedPolicy(release, version)),
				operations:   []operationRecord{succeeded, succeeded, changed(policy)},
				confirmation: confirmationMismatched([]setting.Unit{policy}),
			}},
			want: "  owner/repo: failed\n" +
				"    Update request (patterns to remove [branch \"feature/*\", branch \"old/*\"]): succeeded\n" +
				"    Update request (patterns to add [branch \"release/*\", tag \"v*\"]): not started\n" +
				"    Precondition: environments.production.deployment_branch_policy is not the value expected after the preceding update\n" +
				"    Desired state: does not match\n\n" + rollbackNote,
		},
		{
			name: "removal not started by the precondition shows the precondition after its removal line and before the additions",
			records: []changeRecord{{
				change: deploymentPatternsChange(t, "production",
					selectedEnvironment(7, "production", []setting.DeploymentPattern{branchPattern("a"), branchPattern("b"), branchPattern("c")}, 1, 2, 3),
					selectedPolicy(branchPattern("d"), branchPattern("e"))),
				operations:   []operationRecord{succeeded, changed(policy)},
				confirmation: confirmationMismatched([]setting.Unit{policy}),
			}},
			want: "  owner/repo: failed\n" +
				"    Update request (patterns to remove [branch \"a\"]): succeeded\n" +
				"    Update request (patterns to remove [branch \"b\", branch \"c\"]): not started\n" +
				"    Precondition: environments.production.deployment_branch_policy is not the value expected after the preceding update\n" +
				"    Update request (patterns to add [branch \"d\", branch \"e\"]): not started\n" +
				"    Desired state: does not match\n\n" + rollbackNote,
		},
		{
			name: "addition of unknown outcome after a creation is named by the environment and its policy once",
			records: []changeRecord{
				completedRecord(allowAutoMergeChange()),
				{
					change:       creationWithPatternsChange(t, "production", selectedPolicy(main, version)),
					operations:   []operationRecord{succeeded, started(github.UpdateUnknown)},
					confirmation: confirmationMismatched([]setting.Unit{policy}),
				},
			},
			want: "  owner/repo\n" +
				"    general.allow_auto_merge: completed\n" +
				"    environments.production + environments.production.deployment_branch_policy: failed\n" +
				"      Update request (environments.production): succeeded\n" +
				"      Update request (patterns to add [branch \"main\"]): unknown\n" +
				"      Update request (patterns to add [tag \"v*\"]): not started\n" +
				"      Desired state: does not match (environments.production.deployment_branch_policy)\n\n" +
				"Note: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			name: "environment not as expected before a later update after a creation names the environment",
			records: []changeRecord{{
				change:       creationWithPatternsChange(t, "production", selectedPolicy(main, version)),
				operations:   []operationRecord{succeeded, succeeded, changed(existence)},
				confirmation: confirmationMismatched([]setting.Unit{existence}),
			}},
			want: "  owner/repo: failed\n" +
				"    Update request (environments.production): succeeded\n" +
				"    Update request (patterns to add [branch \"main\"]): succeeded\n" +
				"    Update request (patterns to add [tag \"v*\"]): not started\n" +
				"    Precondition: environments.production is not the environment expected after the preceding update\n" +
				"    Desired state: does not match (environments.production)\n\n" + rollbackNote,
		},
		{
			name: "existing environment changed before a later update is shown as changed since approval",
			records: []changeRecord{{
				change: deploymentPatternsChange(t, "production",
					selectedEnvironment(7, "production", []setting.DeploymentPattern{branchPattern("feature/*")}, 11), selectedPolicy(release)),
				operations:   []operationRecord{succeeded, changed(existence)},
				confirmation: confirmationMismatched([]setting.Unit{policy}),
			}},
			want: "  owner/repo: failed\n" +
				"    Update request (patterns to remove [branch \"feature/*\"]): succeeded\n" +
				"    Update request (patterns to add [branch \"release/*\"]): not started\n" +
				"    Precondition: environments.production changed since approval\n" +
				"    Desired state: does not match\n\n" + rollbackNote,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeChangeReport(&out, []repositoryRecord{{target: target, changes: tc.records}}); err != nil {
				t.Fatalf("writeChangeReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteChangeReport_RepositoryVariables は、変数の変更結果を名前で示し、値を示さないことを確かめる。
//
//trace:checks INV-005 FR-013
func TestWriteChangeReport_RepositoryVariables(t *testing.T) {
	records := []changeRecord{
		completedRecord(variableCreationChange(t, "GO_VERSION", "s3cr3t-created")),
		{change: variableValueChange(t, "NODE_VERSION", "s3cr3t-before", "s3cr3t-after"), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: observation.ErrUnprocessable})}},
		{change: variableCreationChange(t, "RUBY_VERSION", "s3cr3t-stopped")},
	}
	var out bytes.Buffer
	if err := writeChangeReport(&out, []repositoryRecord{{target: mustReference(t, "owner/repo"), changes: records}}); err != nil {
		t.Fatalf("writeChangeReport() error = %v", err)
	}
	want := "  owner/repo\n" +
		"    actions.variables.GO_VERSION: completed\n" +
		"    actions.variables.NODE_VERSION: failed\n      Update request: rejected\n      Desired state: not checked\n" +
		"    actions.variables.RUBY_VERSION: not attempted\n      Stopped: a preceding change did not complete\n" +
		"\nNote: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
	if out.String() != want {
		t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), want)
	}
}

// TestWriteChangeReport_RepositoryVariableDeletions は、削除の変更結果も名前だけで示し、失われる値を示さないことを確かめる。
// 論理的な設定変更を管理設定の名前で示すことは表示仕様の apply に従う。
//
//trace:checks INV-005 FR-013 QR-002
func TestWriteChangeReport_RepositoryVariableDeletions(t *testing.T) {
	changed := setting.RepositoryVariableUnit(mustVariableName(t, "OLD_FLAG"))
	records := []changeRecord{
		completedRecord(variableDeletionChange(t, "LEGACY", "s3cr3t-deleted")),
		{change: variableDeletionChange(t, "OLD_FLAG", "s3cr3t-approved"), operations: []operationRecord{{precondition: changedPrecondition(changed)}}},
	}
	var out bytes.Buffer
	if err := writeChangeReport(&out, []repositoryRecord{{target: mustReference(t, "owner/repo"), changes: records}}); err != nil {
		t.Fatalf("writeChangeReport() error = %v", err)
	}
	want := "  owner/repo\n" +
		"    actions.variables.LEGACY: completed\n" +
		"    actions.variables.OLD_FLAG: not attempted\n      Precondition: actions.variables.OLD_FLAG changed since approval\n" +
		"\nNote: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
	if out.String() != want {
		t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), want)
	}
}

// TestWriteChangeReport_EnvironmentVariables は、Environment Variable の変更結果を Environment と変数の名前で示すことを確かめる。
//
//trace:checks FR-013 INV-005 QR-002
func TestWriteChangeReport_EnvironmentVariables(t *testing.T) {
	target := mustReference(t, "example/project-a")
	region := setting.EnvironmentVariableUnit(mustEnvironmentName(t, "production"), mustVariableName(t, "REGION"))
	cases := []struct {
		name    string
		records []changeRecord
		want    string
	}{
		{
			name: "variables after a rejected creation of their environment are not attempted",
			records: []changeRecord{
				{change: creationChange(t, "staging"), operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: observation.ErrUnprocessable})}},
				{change: createdEnvironmentVariableChange(t, "staging", "REGION", "ap-northeast-1")},
				{change: createdEnvironmentVariableChange(t, "staging", "DEBUG", "true")},
			},
			want: "  example/project-a\n" +
				"    environments.staging: failed\n" +
				"      Update request: rejected\n" +
				"      Desired state: not checked\n" +
				"    environments.staging.variables.REGION: not attempted\n" +
				"      Stopped: a preceding change did not complete\n" +
				"    environments.staging.variables.DEBUG: not attempted\n" +
				"      Stopped: a preceding change did not complete\n",
		},
		{
			name: "variable changed since approval names the environment and the variable",
			records: []changeRecord{{
				change: environmentVariableValueChange(t, "production",
					observedEnvironment(7, "Production", setting.DeploymentBranchPolicyAll).WithVariables(variables(observation.Variable{Name: "REGION", Value: "us-east-1"})),
					"REGION", "us-east-1", "ap-northeast-1"),
				operations: []operationRecord{{precondition: changedPrecondition(region)}},
			}},
			want: "  example/project-a: not attempted\n    Precondition: environments.production.variables.REGION changed since approval\n",
		},
		{
			// 基準は承認時の観測ではなく、先行する論理的な設定変更による作成のため、承認のあとの変化とは示さない
			name: "variable in an environment created by a preceding change and replaced since names the environment as not expected after the preceding update",
			records: []changeRecord{
				completedRecord(creationChange(t, "staging")),
				{
					change:     createdEnvironmentVariableChange(t, "staging", "REGION", "ap-northeast-1"),
					operations: []operationRecord{{precondition: changedPrecondition(setting.EnvironmentUnit(mustEnvironmentName(t, "staging")))}},
				},
			},
			want: "  example/project-a\n" +
				"    environments.staging: completed\n" +
				"    environments.staging.variables.REGION: not attempted\n" +
				"      Precondition: environments.staging is not the environment expected after the preceding update\n" +
				"\nNote: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			// 承認したのは作成で、削除と失われる値を示していないため、作成のあとに見つかった変数を消さずに不一致として示す
			name: "creation with a declared absence whose variable exists afterwards names the variable that does not match",
			records: []changeRecord{{
				change: environmentCreationWithAbsentVariableChange(t, "staging", "DEBUG"), operations: []operationRecord{started(github.UpdateSucceeded)},
				confirmation: confirmationMismatched([]setting.Unit{setting.EnvironmentVariableUnit(mustEnvironmentName(t, "staging"), mustVariableName(t, "DEBUG"))}),
			}},
			want: "  example/project-a: failed\n" +
				"    Update request: succeeded\n" +
				"    Desired state: does not match (environments.staging.variables.DEBUG)\n" +
				"\nNote: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeChangeReport(&out, []repositoryRecord{{target: target, changes: tc.records}}); err != nil {
				t.Fatalf("writeChangeReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("writeChangeReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestConfirmationText_Mismatched は、期待状態との不一致に、二つ以上の管理設定をまとめた論理的な設定変更でだけ、一致しなかった管理設定を添えることを確かめる。
//
//trace:checks FR-013
func TestConfirmationText_Mismatched(t *testing.T) {
	cases := []struct {
		name       string
		change     changeplan.LogicalChange
		mismatched []setting.Unit
		want       string
	}{
		{
			name: "two mismatched settings of a bundle are joined in order", change: mergeMethodSwapChange(t),
			mismatched: []setting.Unit{setting.RepositorySettingUnit(setting.AllowSquashMerge), setting.RepositorySettingUnit(setting.AllowMergeCommit)},
			want:       "does not match (general.allow_squash_merge, general.allow_merge_commit)",
		},
		{
			// 行の名前が管理設定を示すため
			name: "mismatch of a single setting change is not named", change: allowAutoMergeChange(), mismatched: []setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge)},
			want: "does not match",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := changeRecord{change: tc.change, confirmation: confirmationMismatched(tc.mismatched)}
			if got := confirmationText(record); got != tc.want {
				t.Errorf("confirmationText() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestUpdateRequestLabel_EnvironmentVariables は、Environment Variable の更新操作を、Environment と変数の宣言の名前で示すことを確かめる。
//
//trace:checks FR-013
func TestUpdateRequestLabel_EnvironmentVariables(t *testing.T) {
	approved := observedEnvironment(7, "Production", setting.DeploymentBranchPolicyAll).WithVariables(variables(observation.Variable{Name: "region", Value: "a"}))
	cases := []struct {
		name      string
		operation changeplan.UpdateOperation
	}{
		{name: "creation is named by the variable", operation: createdEnvironmentVariableChange(t, "production", "REGION", "a").Operations[0]},
		{name: "value change is named by the variable", operation: environmentVariableValueChange(t, "production", approved, "REGION", "a", "b").Operations[0]},
		{name: "deletion is named by the variable", operation: environmentVariableDeletionChange(t, "production", approved, "REGION", "a").Operations[0]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := updateRequestLabel(tc.operation, nil), "environments.production.variables.REGION"; got != want {
				t.Errorf("updateRequestLabel() = %q, want %q", got, want)
			}
		})
	}
}

// TestUpdateRequestLabel_ProtectionSettings は、自己承認の禁止、デプロイの待機時間、管理者による迂回の更新操作を、その管理設定の宣言の名前で示すことを確かめる。
//
//trace:checks FR-013
func TestUpdateRequestLabel_ProtectionSettings(t *testing.T) {
	approved := withReviewers(observedEnvironment(7, "Production", setting.DeploymentBranchPolicyAll), false, 1)
	cases := []struct {
		name      string
		operation changeplan.UpdateOperation
		want      string
	}{
		{
			name:      "prevent_self_review update is named by the setting",
			operation: protectionItemChange(t, "production", approved, setting.EnvironmentPreventSelfReview, setting.BoolValue(true)).Operations[0],
			want:      "environments.production.prevent_self_review",
		},
		{
			name:      "wait_timer update is named by the setting",
			operation: protectionItemChange(t, "production", approved, setting.EnvironmentWaitTimer, setting.WaitTimerValue(30)).Operations[0],
			want:      "environments.production.wait_timer",
		},
		{
			name:      "can_admins_bypass update is named by the setting",
			operation: protectionItemChange(t, "production", approved, setting.EnvironmentAdminBypass, setting.BoolValue(true)).Operations[0],
			want:      "environments.production.can_admins_bypass",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := updateRequestLabel(tc.operation, nil); got != tc.want {
				t.Errorf("updateRequestLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestUpdateRequestLabel_EnvironmentDeletion は、Environment の削除の更新操作を、Environment の宣言の名前で示すことを確かめる。
// 宣言の綴りと観測の綴りを変え、観測の綴りで示す実装を失敗させる。
//
//trace:checks FR-013
func TestUpdateRequestLabel_EnvironmentDeletion(t *testing.T) {
	operation := environmentDeletionChange(t, "production", deletableEnvironment(7, "Production")).Operations[0]
	if got, want := updateRequestLabel(operation, nil), "environments.production"; got != want {
		t.Errorf("updateRequestLabel() = %q, want %q", got, want)
	}
}

// TestUpdateRequestLabel_Rulesets は、Ruleset の更新操作を、Ruleset の宣言の名前で示すことを確かめる。
//
//trace:checks FR-013
func TestUpdateRequestLabel_Rulesets(t *testing.T) {
	cases := []struct {
		name      string
		operation changeplan.UpdateOperation
	}{
		{name: "creation is named by the ruleset", operation: rulesetCreationChange(t, "protect").Operations[0]},
		{name: "value update is named by the ruleset", operation: rulesetValueUpdateChange(t, "protect").Operations[0]},
		{name: "deletion is named by the ruleset", operation: rulesetDeletionChange(t, "protect").Operations[0]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := updateRequestLabel(tc.operation, nil), "rulesets.protect"; got != want {
				t.Errorf("updateRequestLabel() = %q, want %q", got, want)
			}
		})
	}
}

func TestUpdateRequestLabel_UndefinedKindPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("updateRequestLabel() did not panic")
		}
	}()
	updateRequestLabel(changeplan.UpdateOperation{Kind: changeplan.DefaultSetupUpdate + 1}, nil)
}

// TestChangesDeploymentPattern は、すべての種類について、個別パターンを加えるか取り除く二つの種類だけが、Update request の行をまとめる対象に当たることを確かめる。
func TestChangesDeploymentPattern(t *testing.T) {
	patternChanges := []changeplan.UpdateOperationKind{changeplan.DeploymentPatternAddition, changeplan.DeploymentPatternRemoval}
	for kind := changeplan.SettingUpdate; kind <= changeplan.DefaultSetupUpdate; kind++ {
		want := slices.Contains(patternChanges, kind)
		t.Run(fmt.Sprintf("kind %d changes a pattern: %t", kind, want), func(t *testing.T) {
			if got := changesDeploymentPattern(changeplan.UpdateOperation{Kind: kind}); got != want {
				t.Errorf("changesDeploymentPattern() = %t, want %t", got, want)
			}
		})
	}

	// 最後の種類の次の値で止まることは、上のループの上限が最後の種類であることも確かめる
	t.Run("undefined kind panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("changesDeploymentPattern() did not panic")
			}
		}()
		changesDeploymentPattern(changeplan.UpdateOperation{Kind: changeplan.DefaultSetupUpdate + 1})
	})
}
