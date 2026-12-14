package executionview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

const (
	// wantIdentityMismatchCause は、リポジトリ ID の不一致の行が末尾に添える、入れ替わった可能性と次にすること。
	wantIdentityMismatchCause = "; the repository may have been replaced by another repository with the same name; check the repository on GitHub, then run reco again"
	// wantEnvironmentExistenceUnknown と wantRulesetExistenceUnknown は、存在を判定できない確認失敗の文。
	wantEnvironmentExistenceUnknown = "not confirmed (an environment on GitHub has a name that reco cannot compare with the declared one, such as one with non-ASCII characters, so reco cannot tell whether this environment exists)"
	wantRulesetExistenceUnknown     = "not confirmed (a ruleset on GitHub has a name that reco cannot compare with the declared one, such as one with non-ASCII characters, so reco cannot tell whether this ruleset exists)"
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
		{name: "environment existence unknown is not confirmed as environment existence", unit: variable, reason: observation.UnverifiableExistenceUnknown, want: wantEnvironmentExistenceUnknown},
		{name: "ruleset existence unknown is not confirmed as ruleset existence", unit: ruleset, reason: observation.UnverifiableExistenceUnknown, want: wantRulesetExistenceUnknown},
		{name: "uninterpreted parts are not confirmed", unit: ruleset, reason: observation.UnverifiableUninterpretedParts, want: "not confirmed (the ruleset contains parts that reco does not interpret)"},
		// 知らない値も、宣言が効いていないのではなく reco が確かめられなかったことを表す
		{name: "unknown value is not confirmed whatever the setting", unit: setting.RepositorySettingUnit(setting.AllowedActions), reason: observation.UnverifiableUnknownValue, want: "not confirmed (GitHub returned a value that reco does not know)"},
		// 返らなかった値も、宣言が効いていないのではなく reco が確かめられなかったことを表す
		{name: "value not returned is not confirmed whatever the setting", unit: setting.RepositorySettingUnit(setting.Topics), reason: observation.UnverifiableNotReturned, want: "not confirmed (GitHub did not return the value)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 確認失敗の形を変えるのは期待値が存在しないことだけのため、どの行も同じ期待値で作る
			confirmation := execution.ConfirmationUnavailable(tc.unit, tc.reason, setting.BoolValue(true))
			if got := unavailableConfirmationText(confirmation.FailureKind(), tc.unit, tc.reason); got != tc.want {
				t.Errorf("unavailableConfirmationText() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("uninterpreted parts left after a ruleset deletion are not in effect", func(t *testing.T) {
		confirmation := execution.ConfirmationUnavailable(ruleset, observation.UnverifiableUninterpretedParts, setting.Absent())
		want := "not in effect (the ruleset contains parts that reco does not interpret)"
		if got := unavailableConfirmationText(confirmation.FailureKind(), ruleset, observation.UnverifiableUninterpretedParts); got != want {
			t.Errorf("unavailableConfirmationText() = %q, want %q", got, want)
		}
	})

	// 観測が作らない組を、ほかの種類の文言で黙って埋めない
	panicCases := []struct {
		name    string
		failure execution.ConfirmationFailureKind
		unit    setting.Unit
		reason  observation.UnavailableReason
	}{
		{name: "undefined reason panics", failure: execution.ConfirmationFailureNotConfirmed, unit: ruleset},
		{name: "existence unknown of a setting without a name panics", failure: execution.ConfirmationFailureNotConfirmed, unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), reason: observation.UnverifiableExistenceUnknown},
		{name: "uninterpreted parts of a setting other than a ruleset panic", failure: execution.ConfirmationFailureNotConfirmed, unit: variable, reason: observation.UnverifiableUninterpretedParts},
		{name: "uninterpreted parts of a setting other than a ruleset against the absence panic", failure: execution.ConfirmationFailureNotInEffect, unit: variable, reason: observation.UnverifiableUninterpretedParts},
		{name: "not-in-effect reason of a not-confirmed failure panics", failure: execution.ConfirmationFailureNotConfirmed, unit: ruleset, reason: observation.RepositoryVisibility(repository.VisibilityPrivate)},
		{name: "undefined reason of a not-in-effect failure panics", failure: execution.ConfirmationFailureNotInEffect, unit: ruleset},
		{name: "not-confirmed reason of a not-in-effect failure panics", failure: execution.ConfirmationFailureNotInEffect, unit: ruleset, reason: observation.UnverifiableUnknownValue},
		{name: "zero upper setting state condition of a not-in-effect failure panics", failure: execution.ConfirmationFailureNotInEffect, unit: ruleset, reason: observation.UpperSettingStateCondition{}},
		{name: "zero visibility condition of a not-in-effect failure panics", failure: execution.ConfirmationFailureNotInEffect, unit: ruleset, reason: observation.VisibilityCondition{}},
		{name: "zero parent existence condition of a not-in-effect failure panics", failure: execution.ConfirmationFailureNotInEffect, unit: ruleset, reason: observation.ParentExistenceCondition{}},
		{name: "undefined failure panics", unit: ruleset, reason: observation.RepositoryVisibility(repository.VisibilityPrivate)},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("unavailableConfirmationText() did not panic")
				}
			}()
			_ = unavailableConfirmationText(tc.failure, tc.unit, tc.reason)
		})
	}
}

// TestNotInEffectText_EveryRetrievalConditionHasText は、取得条件の一覧のどれにも、効いていない確認失敗の文言があることを確かめる。
// 文言のない条件では止まるため、一覧に条件を足して文言を足し忘れると、この呼び出しで失敗する。
func TestNotInEffectText_EveryRetrievalConditionHasText(t *testing.T) {
	ruleset := setting.RulesetUnit(mustRulesetName(t, "protect"))
	for _, condition := range observation.RetrievalConditions() {
		t.Run(fmt.Sprintf("listed condition %#v has a text", condition), func(t *testing.T) {
			_ = notInEffectText(ruleset, condition)
		})
	}
}

// TestOutsideChangeText は、変更対象外の設定の予期しない変化を、Other settings: の行に名前と両側の値で示す規則を確かめる。
//
//trace:checks INV-001 QR-002
func TestOutsideChangeText(t *testing.T) {
	cases := []struct {
		name   string
		change execution.UnexpectedOutsideChange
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
			change: outsideChange(setting.RepositorySettingUnit(setting.AllowedActions), unknownOutside(), execution.ObservedOutsideValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll))),
			want:   "Other settings: actions.permissions.allowed_actions changed (unknown value) -> all (cause not determined)",
		},
		{
			name:   "unknown value after the update is shown as unknown value",
			change: outsideChange(setting.RepositorySettingUnit(setting.SHAPinningRequired), execution.ObservedOutsideValue(setting.BoolValue(true)), unknownOutside()),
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
func TestChangeError(t *testing.T) {
	target := mustReference(t, "owner/repo")

	t.Run("not attempted without a cause is an error naming the target", func(t *testing.T) {
		record := recordOf(allowAutoMergeChange(), notStarted(execution.IdentityMismatchedPrecondition()))
		err := changeError(record, target)
		if err == nil || !strings.Contains(err.Error(), "owner/repo") {
			t.Errorf("changeError() = %v, want an error containing the target", err)
		}
	})

	t.Run("failed wraps the cause without repeating the target it names", func(t *testing.T) {
		cause := fmt.Errorf("update repository owner/repo: %w", &github.UpdateRejection{Status: http.StatusForbidden, Err: observation.ErrForbidden})
		record := recordOf(allowAutoMergeChange(), startedFailing(github.UpdateRejected, failureOf(cause)))
		err := changeError(record, target)
		if !errors.Is(err, observation.ErrForbidden) {
			t.Errorf("changeError() = %v, want it to wrap %v", err, observation.ErrForbidden)
		}
		if n := strings.Count(err.Error(), "owner/repo"); n != 1 {
			t.Errorf("changeError() = %q, want the target once, got %d", err, n)
		}
		if !strings.Contains(err.Error(), string(setting.AllowAutoMerge)) {
			t.Errorf("changeError() = %v, want it to name %q", err, setting.AllowAutoMerge)
		}
	})

	t.Run("detail lines are separated by a bar so that a possible cause keeps its own semicolons", func(t *testing.T) {
		record := mismatchedRecord(allowAutoMergeChange(), setting.BoolValue(false), started(github.UpdateSucceeded))
		err := changeError(record, target)
		if err == nil {
			t.Fatal("changeError() = nil, want an error")
		}
		_, detailText, found := strings.Cut(err.Error(), "failed: ")
		if !found {
			t.Fatalf("changeError() = %q, want the result label before the details", err)
		}
		// 区切りは CLI 仕様が定める ` | ` で、定数の写しではなく仕様の値で確かめる
		parts := strings.Split(detailText, " | ")
		if len(parts) != 3 {
			t.Fatalf("details = %q, want 3 parts split by %q (update request, desired state, possible cause)", detailText, " | ")
		}
		if want := "Possible cause: " + possibleCauseText(settingdef.CauseAutoMergeUnavailable); parts[2] != want {
			t.Errorf("details[2] = %q, want %q", parts[2], want)
		}
		if !strings.Contains(parts[2], "; ") {
			t.Errorf("details[2] = %q, want it to contain a semicolon of its own", parts[2])
		}
	})

	t.Run("failed change of two updates without a cause names both settings", func(t *testing.T) {
		record := toSelectedMismatchRecord(allowedActionsMismatch,
			started(github.UpdateSucceeded), notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))))
		err := changeError(record, target)
		want := "actions.permissions.allowed_actions + actions.permissions.selected_actions"
		if err == nil || !strings.Contains(err.Error(), "owner/repo") || !strings.Contains(err.Error(), want) {
			t.Errorf("changeError() = %v, want an error containing the target and %q", err, want)
		}
	})
}

// TestPossibleCauseText は、原因の候補の種類ごとの文言を確かめる。候補を添える条件は実行が導くため、execution が確かめる。
//
//trace:checks FR-013
func TestPossibleCauseText(t *testing.T) {
	want := map[settingdef.PossibleCauseKind]string{
		settingdef.CauseAutoMergeUnavailable: "auto-merge is not available for private repositories on GitHub Free, where GitHub may accept the update without applying it; " +
			"if so, set allow_auto_merge to false or remove it from the configuration file",
		settingdef.CauseWikiUnavailable: "wikis are not available for private repositories on GitHub Free, where GitHub may accept the update without applying it; " +
			"if so, set has_wiki to false or remove it from the configuration file",
		settingdef.CauseEnvironmentCreatedByWorkflow: "a workflow that references the environment may have run after the deletion, where GitHub creates an environment of the same name; " +
			"remove the references to the environment from the workflows, then run reco plan and apply again",
		settingdef.CauseProcessingNotFinished: "GitHub may not have finished the code scanning default setup run, after which it applies the change; " +
			"wait for the CodeQL Setup run in GitHub Actions to finish, then run reco plan to check",
		settingdef.CauseNoEligibleReviewer: "the declared reviewers may include no one who can review deployments, such as only IDs of users that do not exist; correct the IDs and apply again",
		settingdef.CauseProtectionRuleUnavailableOnPlan: "the plan of the repository owner may not allow required reviewers or wait timers on private repositories, " +
			"where GitHub rejects even an update that removes them; if so, remove this setting of the environment from the configuration file",
		settingdef.CauseAdminBypassHandlingChanged: "GitHub may have changed how it handles can_admins_bypass, which its REST API documentation does not list; " +
			"remove can_admins_bypass from the configuration file and set it in the environment settings on GitHub",
		settingdef.CauseVariableNameTaken: "a variable of the same name, ignoring case, may have been created after reco read the variables just before the update; run reco plan to see the current value",
		settingdef.CauseVariableLimitReached: "the value may exceed 48,000 bytes, or the variables may have reached the limit of GitHub (500 for a repository, 100 for an environment); " +
			"shorten the value or remove unneeded variables on GitHub, then apply again",
		settingdef.CauseVariableValueTooLarge:   "the value may exceed 48,000 bytes, the limit of GitHub; shorten the value and apply again",
		settingdef.CauseOIDCClaimKeyNotAccepted: "include_claim_keys may contain a key that GitHub does not accept, such as a key with uppercase letters or one that GitHub does not define; correct the keys and apply again",
		settingdef.CauseDefaultSetupLanguageNotAccepted: "languages may contain a name that GitHub does not use or a language that the repository does not contain; " +
			"correct languages and apply again",
		settingdef.CauseDefaultSetupNeedsActions: "GitHub Actions may be disabled for the repository, where GitHub rejects configuring default setup; enable GitHub Actions, then run reco plan and apply again",
		settingdef.CauseDefaultSetupRunInProgress: "another default setup configuration may still be running, during which GitHub rejects a different configuration; " +
			"wait for the CodeQL Setup run in GitHub Actions to finish, then run reco plan and apply again",
		settingdef.CauseRulesetNameTaken: "a ruleset of the same name, ignoring case, may have been created after reco read the rulesets just before the update; " +
			"run reco plan, which then no longer shows this ruleset as a creation",
		settingdef.CauseRulesetValueNotAccepted: "GitHub may not accept a declared value, such as a bypass actor, the integration_id of an app not installed on the repository, " +
			"or a required deployment environment that no longer exists; correct the value and apply again",
		settingdef.CausePrerequisiteNotSatisfied: "a setting that this update requires may have changed after approval, and GitHub rejects the update until that setting is restored; " +
			"run reco plan to see whether the change can still be applied",
		settingdef.CauseDestinationRemoved: "the target of this update, or the environment it belongs to, may have been deleted after reco read it just before the update; " +
			"run reco plan to see the current state",
		settingdef.CauseImmutableSubjectEnforced: "GitHub may enforce the immutable subject on this repository, as it does for repositories created, renamed, or transferred after July 15, 2026, " +
			"and keep use_immutable_subject true while accepting false; " +
			"run reco plan to check that use_immutable_subject is still true, and if so, set it to true or remove it from the configuration file",
		settingdef.CauseIneligibleReviewersDropped: "GitHub may have dropped declared reviewers who cannot review deployments, such as IDs of users that do not exist or users without access to the repository; " +
			"run reco plan to see the current reviewers, check those IDs and the access of those users to the repository, then apply again",
	}
	for _, kind := range settingdef.PossibleCauseKinds() {
		t.Run(fmt.Sprintf("kind %d has its text", kind), func(t *testing.T) {
			if got := possibleCauseText(kind); got != want[kind] || got == "" {
				t.Errorf("possibleCauseText(%d) = %q, want %q", kind, got, want[kind])
			}
		})
		t.Run(fmt.Sprintf("kind %d shows a possibility and a next step", kind), func(t *testing.T) {
			if got := possibleCauseWordingOf(kind); got.possibility == "" || got.nextStep == "" {
				t.Errorf("possibleCauseWordingOf(%d) = %+v, want both a possibility and a next step", kind, got)
			}
		})
	}

	t.Run("undefined kind panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("possibleCauseText() did not panic")
			}
		}()
		_ = possibleCauseText(0)
	})
}

// TestPossibleCauseText_ProcessingNotFinishedNamesDefaultSetup は、処理が終わっていない候補の文言が名指す CodeQL の Default setup の実行が、
// 受け付けたあとも処理を続ける設定を持つ唯一の更新エンドポイントであることを確かめる。
// 処理を続ける設定を持つ更新エンドポイントを足したとき、文言が別の処理を名指したままになるのを検出する。
func TestPossibleCauseText_ProcessingNotFinishedNamesDefaultSetup(t *testing.T) {
	for _, contract := range settingdef.All().UpdateEndpointContracts {
		if len(contract.ProcessedAfterAcceptance) > 0 && contract.Endpoint != settingdef.EndpointCodeScanningDefaultSetup {
			t.Errorf("the update endpoint %d processes %v after the acceptance, want only the code scanning default setup", contract.Endpoint, contract.ProcessedAfterAcceptance)
		}
	}
}

// TestCharacterizationScenariosShowEveryPossibleCause は、原因の候補の種類のどれにも、その文言を表示する特性テストの場面があることを確かめる。
// 原因の候補の種類を足しても特性テストの場面の欠けを検出できるようにする。
func TestCharacterizationScenariosShowEveryPossibleCause(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "cmd", "testdata", "characterization", "*.golden"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("golden files = %v, error = %v, want at least one", paths, err)
	}
	var goldens strings.Builder
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		goldens.Write(data)
	}
	for _, kind := range settingdef.PossibleCauseKinds() {
		t.Run(fmt.Sprintf("kind %d is shown by a scenario", kind), func(t *testing.T) {
			if needle := "Possible cause: " + possibleCauseText(kind); !strings.Contains(goldens.String(), needle) {
				t.Errorf("no characterization scenario shows %q", needle)
			}
		})
	}
}

// TestPreconditionText_NoReasonForAnUnblockedCheck は、更新操作を開始した変更前提と確かめていない変更前提には、開始しなかった理由がないことを確かめる。
func TestPreconditionText_NoReasonForAnUnblockedCheck(t *testing.T) {
	cases := []struct {
		name  string
		check execution.PreconditionCheck
	}{
		{name: "held precondition panics", check: execution.HeldPrecondition()},
		{name: "unchecked precondition panics", check: execution.PreconditionCheck{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("preconditionText() did not panic")
				}
			}()
			_ = preconditionText(allowAutoMergeChange(), 0, tc.check)
		})
	}
}

// TestObservationFailureText は、変更前提と期待状態を確かめられなかった原因を、読み取りの失敗、中断、アーカイブに分けて示す規則を確かめる。
//
//trace:checks QR-002
func TestObservationFailureText(t *testing.T) {
	cases := []struct {
		name    string
		failure execution.OperationFailure
		want    string
	}{
		{name: "failed read is shown as a read failure", failure: failureOf(observation.ErrNotFound), want: "not confirmed (read failed)"},
		// 中断で終わった要求は通信の失敗も包むため、利用者が止めた実行を読み取りの失敗と示さない
		{name: "interruption is shown as an interruption", failure: interruptedFailure(context.Canceled), want: "not confirmed (interrupted)"},
		// 観測は対象を名指してアーカイブ済みの error を包む。読み取りは成功しているため、読み取りの失敗と示さない
		{name: "archived repository is shown as archived", failure: failureOf(fmt.Errorf("repository owner/repo: %w", observation.ErrArchivedRepository)), want: "not confirmed (the repository is archived)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observationFailureText(tc.failure); got != tc.want {
				t.Errorf("observationFailureText() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestWriteReport_SingleChange は、論理的な設定変更が1件のとき、リポジトリの行に結果と理由を書く表示を確かめる。
//
//trace:checks FR-013 QR-002
func TestWriteReport_SingleChange(t *testing.T) {
	target := mustReference(t, "owner/repo")
	change := allowAutoMergeChange()
	outside := []execution.UnexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)}
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name   string
		record execution.ChangeRecord
		want   string
	}{
		{
			name:   "complete",
			record: completedRecord(change),
			want:   "  owner/repo: completed\n\nApply complete.\nRepositories completed: 1\n",
		},
		{
			name:   "not attempted because the repository ID differs",
			record: recordOf(change, notStarted(execution.IdentityMismatchedPrecondition())),
			want:   "  owner/repo: not attempted\n    Precondition: repository ID differs from the approved repository" + wantIdentityMismatchCause + "\n",
		},
		{
			name:   "not attempted because the current value changed",
			record: recordOf(change, notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge)))),
			want:   "  owner/repo: not attempted\n    Precondition: general.allow_auto_merge changed since approval\n",
		},
		{
			name:   "not attempted because the value shown as a side effect changed names that setting rather than allowed_actions",
			record: recordOf(selectedToAllChange(), notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.SelectedActions)))),
			want:   "  owner/repo: not attempted\n    Precondition: actions.permissions.selected_actions changed since approval\n",
		},
		{
			name:   "not attempted because the declared branch no longer exists names the branch rather than the default branch",
			record: recordOf(defaultBranchChange("main", "release/v1"), notStarted(execution.DeclaredBranchAbsentPrecondition("release/v1"))),
			want:   "  owner/repo: not attempted\n    Precondition: branch \"release/v1\" does not exist on GitHub\n",
		},
		{
			// Precondition: が更新直前の失敗を読むことを確かめる
			name:   "unconfirmed precondition shows the cause of the failure before the update",
			record: recordOf(change, unconfirmed(interruptedFailure(context.Canceled))),
			want:   "  owner/repo: not attempted\n    Precondition: not confirmed (interrupted)\n",
		},
		{
			name:   "rejected update has no note",
			record: recordOf(change, rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
			want:   "  owner/repo: failed\n    Update request: rejected\n    Desired state: not checked\n",
		},
		{
			name:   "rejected update shows each possible cause on its own line in order",
			record: recordOf(rulesetCreationChange(t, "protect"), rejectedWith(http.StatusUnprocessableEntity, observation.ErrUnprocessable)),
			want: "  owner/repo: failed\n    Update request: rejected\n    Desired state: not checked\n" +
				"    Possible cause: " + possibleCauseText(settingdef.CauseRulesetNameTaken) + "\n" +
				"    Possible cause: " + possibleCauseText(settingdef.CauseRulesetValueNotAccepted) + "\n",
		},
		{
			name:   "unknown outcome with a matching state",
			record: confirmedRecord(change, execution.ConfirmationMatched(), started(github.UpdateUnknown)),
			want: "  owner/repo: failed\n    Update request: unknown\n" +
				"    Desired state: matches (update outcome still unknown)\n\nNote: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			// Desired state: が更新後の失敗を読むことを確かめる
			name: "unconfirmed state after a success shows the cause of the failure after the update",
			record: confirmedRecord(change, execution.ConfirmationObservationFailed(failureOf(fmt.Errorf("repository owner/repo: %w", observation.ErrArchivedRepository))),
				started(github.UpdateSucceeded)),
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not confirmed (the repository is archived)\n\n" +
				rollbackNote,
		},
		{
			name:   "success with a changed repository ID",
			record: confirmedRecord(change, execution.ConfirmationIdentityMismatch(), started(github.UpdateSucceeded)),
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not confirmed (repository ID differs from the approved repository)" + wantIdentityMismatchCause + "\n\n" +
				rollbackNote,
		},
		{
			name: "success with an unavailable desired value shows that the declaration is not in effect with the reason",
			record: confirmedRecord(allowedActionsChange(),
				execution.ConfirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UpperSettingState(setting.ActionsEnabled), allowedActionsChange().ManagedSettings[0].Desired),
				started(github.UpdateSucceeded)),
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not in effect (GitHub Actions is disabled)\n\n" +
				rollbackNote,
		},
		{
			name:   "success with a mismatch shows the possible cause after the desired state",
			record: mismatchedRecord(change, setting.BoolValue(false), started(github.UpdateSucceeded)),
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: does not match\n" +
				"    Possible cause: " + possibleCauseText(settingdef.CauseAutoMergeUnavailable) + "\n\n" +
				rollbackNote,
		},
		{
			name:   "other setting change",
			record: execution.NewChangeRecord(change, []execution.OperationRecord{started(github.UpdateSucceeded)}, execution.ConfirmationMatched(), outside, nil),
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: matches\n" +
				"    Other settings: general.delete_branch_on_merge changed false -> true (cause not determined)\n\n" +
				rollbackNote,
		},
		{
			name: "other setting change with permission level values",
			record: execution.NewChangeRecord(canApprovePullRequestReviewsChange(), []execution.OperationRecord{started(github.UpdateSucceeded)}, execution.ConfirmationMatched(),
				[]execution.UnexpectedOutsideChange{outsideChange(
					setting.RepositorySettingUnit(setting.DefaultWorkflowPermissions),
					execution.ObservedOutsideValue(setting.PermissionLevelValue(setting.PermissionRead)),
					execution.ObservedOutsideValue(setting.PermissionLevelValue(setting.PermissionWrite)),
				)}, nil),
			want: "  owner/repo: failed\n    Update request: succeeded\n    Desired state: matches\n" +
				"    Other settings: actions.workflow_permissions.default_workflow_permissions changed read -> write (cause not determined)\n\n" +
				rollbackNote,
		},
		{
			// 完了済みの操作と未開始の操作を示す。未実行にしない
			name: "second update not started because the policy is not the value expected after the first",
			record: toSelectedMismatchRecord(allowedActionsMismatch,
				started(github.UpdateSucceeded), notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)))),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: actions.permissions.allowed_actions is not the value expected after the preceding update\n" +
				"    Desired state: does not match (actions.permissions.allowed_actions)\n\n" + rollbackNote,
		},
		{
			name: "second update not started because the read before it failed",
			record: toSelectedRecord(execution.ConfirmationMismatched([]execution.MismatchedSetting{selectedActionsMismatch}),
				started(github.UpdateSucceeded), unconfirmed(failureOf(observation.ErrNotFound))),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: not confirmed (read failed)\n    Desired state: does not match (actions.permissions.selected_actions)\n\n" + rollbackNote,
		},
		{
			// 宣言した3項目が GitHub の戻す値と同じなら、後続を開始しなくても一致を観測し得る。必要な更新操作の成功を確認していないため failed のまま
			name: "second update not started with a matching state stays failed",
			record: toSelectedRecord(execution.ConfirmationMatched(),
				started(github.UpdateSucceeded), unconfirmed(failureOf(observation.ErrNotFound))),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: not confirmed (read failed)\n    Desired state: matches\n\n" + rollbackNote,
		},
		{
			// 後続の更新操作の Precondition: が、先頭ではなくその更新操作の失敗を読むことを確かめる
			name: "second update not started because of an interruption shows the interruption of the read before it",
			record: toSelectedRecord(execution.ConfirmationObservationFailed(interruptedFailure(context.Canceled)),
				started(github.UpdateSucceeded), unconfirmed(interruptedFailure(context.Canceled))),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "not started") +
				"    Precondition: not confirmed (interrupted)\n    Desired state: not confirmed (interrupted)\n\n" + rollbackNote,
		},
		{
			name:   "rejected first update shows the second not started without a precondition and without a note",
			record: toSelectedRecord(execution.DesiredStateConfirmation{}, rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
			want:   "  owner/repo: failed\n" + updateRequestRows("rejected", "not started") + "    Desired state: not checked\n",
		},
		{
			name:   "rejected second update after the first succeeded has the rollback note",
			record: toSelectedMismatchRecord(selectedActionsMismatch, started(github.UpdateSucceeded), rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "rejected") +
				"    Desired state: does not match (actions.permissions.selected_actions)\n\n" + rollbackNote,
		},
		{
			name:   "unknown first update has the retry note",
			record: toSelectedMismatchRecord(allowedActionsMismatch, started(github.UpdateUnknown)),
			want: "  owner/repo: failed\n" + updateRequestRows("unknown", "not started") + "    Desired state: does not match (actions.permissions.allowed_actions)\n\n" +
				"Note: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			name:   "unknown second update after the first succeeded has the retry note",
			record: toSelectedRecord(execution.ConfirmationMatched(), started(github.UpdateSucceeded), started(github.UpdateUnknown)),
			want: "  owner/repo: failed\n" + updateRequestRows("succeeded", "unknown") +
				"    Desired state: matches (update outcome still unknown)\n\nNote: No automatic retry was performed. Run reco plan to see the remaining changes.\n",
		},
		{
			name:   "both updates succeeded with a mismatch shows both update requests",
			record: toSelectedMismatchRecord(selectedActionsMismatch, started(github.UpdateSucceeded), started(github.UpdateSucceeded)),
			want:   "  owner/repo: failed\n" + updateRequestRows("succeeded", "succeeded") + "    Desired state: does not match (actions.permissions.selected_actions)\n\n" + rollbackNote,
		},
		{
			name:   "first precondition of two updates not holding is not attempted without update requests",
			record: toSelectedRecord(execution.DesiredStateConfirmation{}, notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)))),
			want:   "  owner/repo: not attempted\n    Precondition: actions.permissions.allowed_actions changed since approval\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := WriteReport(&out, []execution.RepositoryRecord{repositoryOf(target, tc.record)}); err != nil {
				t.Fatalf("WriteReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("WriteReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}

	t.Run("write failure is returned", func(t *testing.T) {
		err := WriteReport(failingWriter{}, []execution.RepositoryRecord{repositoryOf(target, completedRecord(change))})
		if !errors.Is(err, errWrite) {
			t.Errorf("WriteReport() error = %v, want %v", err, errWrite)
		}
	})
}

// TestWriteReport_MultipleChanges は、論理的な設定変更が2件以上のときの集約規則と注記の規則を確かめる。
//
//trace:checks FR-013 INV-005 QR-002
func TestWriteReport_MultipleChanges(t *testing.T) {
	target := mustReference(t, "owner/repo")
	stopped := stoppedRecord(allowAutoMergeChange())
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name    string
		records []execution.ChangeRecord
		want    string
	}{
		{
			name:    "all complete are reported as the repository completed",
			records: []execution.ChangeRecord{completedRecord(deleteBranchOnMergeChange()), completedRecord(allowAutoMergeChange())},
			want:    "  owner/repo: completed\n\nApply complete.\nRepositories completed: 1\n",
		},
		{
			name: "complete then failed shows each setting without a repository result and the rollback note",
			records: []execution.ChangeRecord{
				completedRecord(deleteBranchOnMergeChange()),
				recordOf(allowAutoMergeChange(), rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
			},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: completed\n" +
				"    general.allow_auto_merge: failed\n      Update request: rejected\n      Desired state: not checked\n\n" +
				rollbackNote,
		},
		{
			name: "failed then stopped shows the stop reason",
			records: []execution.ChangeRecord{
				execution.NewChangeRecord(deleteBranchOnMergeChange(), []execution.OperationRecord{started(github.UpdateSucceeded)}, execution.ConfirmationMatched(),
					[]execution.UnexpectedOutsideChange{boolOutsideChange(setting.AllowAutoMerge, false, true)}, nil),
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
			records: []execution.ChangeRecord{recordOf(deleteBranchOnMergeChange(), notStarted(execution.IdentityMismatchedPrecondition())), stopped},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: not attempted\n      Precondition: repository ID differs from the approved repository" + wantIdentityMismatchCause + "\n" +
				"    general.allow_auto_merge: not attempted\n      Stopped: a preceding change did not complete\n",
		},
		{
			name:    "complete then precondition failure has the rollback note",
			records: []execution.ChangeRecord{completedRecord(deleteBranchOnMergeChange()), recordOf(allowAutoMergeChange(), notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))))},
			want: "  owner/repo\n" +
				"    general.delete_branch_on_merge: completed\n" +
				"    general.allow_auto_merge: not attempted\n      Precondition: general.allow_auto_merge changed since approval\n\n" +
				rollbackNote,
		},
		{
			name: "complete then unknown outcome has the retry note",
			records: []execution.ChangeRecord{
				completedRecord(deleteBranchOnMergeChange()),
				confirmedRecord(allowAutoMergeChange(), execution.ConfirmationMatched(), started(github.UpdateUnknown)),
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
			records: []execution.ChangeRecord{
				completedRecord(allowAutoMergeChange()),
				toSelectedMismatchRecord(selectedActionsMismatch, started(github.UpdateSucceeded), rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
				stoppedRecord(defaultWorkflowPermissionsChange()),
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
			records: []execution.ChangeRecord{
				recordOf(allowAutoMergeChange(), rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
				stoppedRecord(toSelectedChange()),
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
			if err := WriteReport(&out, []execution.RepositoryRecord{repositoryOf(target, tc.records...)}); err != nil {
				t.Fatalf("WriteReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("WriteReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteReport_Repositories は、選択したすべての対象リポジトリを宣言順に示す規則、変更不要と停止の行、
// Apply complete. の条件と数え方、対象リポジトリをまたぐ注記の判定を、表示仕様の apply に照らして確かめる。
//
//trace:checks FR-013 INV-005 QR-002
func TestWriteReport_Repositories(t *testing.T) {
	a, b, c := mustReference(t, "example/project-a"), mustReference(t, "example/project-b"), mustReference(t, "example/project-c")
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
	const stoppedByRepository = "    Stopped: a preceding repository did not complete\n"
	mismatched := mismatchedRecord(deleteBranchOnMergeChange(), setting.BoolValue(false), started(github.UpdateSucceeded))
	rejected := recordOf(allowAutoMergeChange(), rejectedWith(http.StatusForbidden, observation.ErrForbidden))
	valueChanged := recordOf(allowAutoMergeChange(), notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))))
	stoppedAutoMerge := stoppedRecord(allowAutoMergeChange())
	stoppedBranch := stoppedRecord(deleteBranchOnMergeChange())

	cases := []struct {
		name    string
		records []execution.RepositoryRecord
		want    string
	}{
		{
			name: "complete, no change needed and complete report two repositories completed",
			records: []execution.RepositoryRecord{
				repositoryOf(a, completedRecord(allowAutoMergeChange())),
				repositoryOf(b),
				repositoryOf(c, completedRecord(defaultWorkflowPermissionsChange())),
			},
			want: "  example/project-a: completed\n  example/project-b: no change needed\n  example/project-c: completed\n\n" +
				"Apply complete.\nRepositories completed: 2\n",
		},
		{
			name: "no change needed after a failure stays no change needed and the repository after it is stopped",
			records: []execution.RepositoryRecord{
				repositoryOf(a, mismatched),
				repositoryOf(b),
				repositoryOf(c, stoppedAutoMerge),
			},
			want: "  example/project-a: failed\n    Update request: succeeded\n    Desired state: does not match\n" +
				"  example/project-b: no change needed\n" +
				"  example/project-c: not attempted\n" + stoppedByRepository + "\n" +
				rollbackNote,
		},
		{
			// 最後の対象リポジトリだけで Apply complete. を判定する実装を失敗させる
			name: "failure followed only by no change needed is not reported as apply complete",
			records: []execution.RepositoryRecord{
				repositoryOf(a, mismatched),
				repositoryOf(b),
			},
			want: "  example/project-a: failed\n    Update request: succeeded\n    Desired state: does not match\n" +
				"  example/project-b: no change needed\n\n" +
				rollbackNote,
		},
		{
			name: "stopped repository with two changes is shown as one line with the reason",
			records: []execution.RepositoryRecord{
				repositoryOf(a, rejected),
				repositoryOf(b, stoppedBranch, stoppedAutoMerge),
			},
			want: "  example/project-a: failed\n    Update request: rejected\n    Desired state: not checked\n" +
				"  example/project-b: not attempted\n" + stoppedByRepository,
		},
		{
			name: "stop by a preceding change and by a preceding repository are worded differently",
			records: []execution.RepositoryRecord{
				repositoryOf(a, recordOf(deleteBranchOnMergeChange(), rejectedWith(http.StatusForbidden, observation.ErrForbidden)), stoppedAutoMerge),
				repositoryOf(b, stoppedAutoMerge),
			},
			want: "  example/project-a\n" +
				"    general.delete_branch_on_merge: failed\n      Update request: rejected\n      Desired state: not checked\n" +
				"    general.allow_auto_merge: not attempted\n      Stopped: a preceding change did not complete\n" +
				"  example/project-b: not attempted\n" + stoppedByRepository,
		},
		{
			name: "complete, failed and stopped is not reported as apply complete",
			records: []execution.RepositoryRecord{
				repositoryOf(a, completedRecord(allowAutoMergeChange())),
				repositoryOf(b, rejected),
				repositoryOf(c, stoppedAutoMerge),
			},
			want: "  example/project-a: completed\n" +
				"  example/project-b: failed\n    Update request: rejected\n    Desired state: not checked\n" +
				"  example/project-c: not attempted\n" + stoppedByRepository + "\n" +
				rollbackNote,
		},
		{
			// 完了以外を含む対象リポジトリは更新を開始していないが、先に完了した対象リポジトリの変更が残る
			name: "precondition failure after a completed repository has the rollback note",
			records: []execution.RepositoryRecord{
				repositoryOf(a, completedRecord(allowAutoMergeChange())),
				repositoryOf(b, valueChanged),
				repositoryOf(c, stoppedAutoMerge),
			},
			want: "  example/project-a: completed\n" +
				"  example/project-b: not attempted\n    Precondition: general.allow_auto_merge changed since approval\n" +
				"  example/project-c: not attempted\n" + stoppedByRepository + "\n" +
				rollbackNote,
		},
		{
			name: "precondition failure in the first repository then a stopped one has no note because no update started",
			records: []execution.RepositoryRecord{
				repositoryOf(a, valueChanged),
				repositoryOf(b, stoppedAutoMerge),
			},
			want: "  example/project-a: not attempted\n    Precondition: general.allow_auto_merge changed since approval\n" +
				"  example/project-b: not attempted\n" + stoppedByRepository,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := WriteReport(&out, tc.records); err != nil {
				t.Fatalf("WriteReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("WriteReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteReport_InternalError は、reco の不具合で止まった論理的な設定変更に Internal error: の行を添え、
// 変更結果を組み立てられない対象リポジトリがあっても、ほかの対象リポジトリの結果と注記を書き切ることを確かめる (表示仕様の Internal error: の行)。
//
//trace:checks INV-005
func TestWriteReport_InternalError(t *testing.T) {
	a, b := mustReference(t, "example/project-a"), mustReference(t, "example/project-b")
	const reportRequest = "; report this bug at " + invariant.BugReportURL + " with the whole error output"
	const stoppedLine = "    Internal error: reco stopped this change because of a bug in reco; the error output shows the details" + reportRequest + "\n"
	internal := errors.New("internal error: broken")

	t.Run("internal error before any update is not attempted without a stopped line", func(t *testing.T) {
		records := []execution.RepositoryRecord{repositoryOf(a, execution.NewChangeRecord(allowAutoMergeChange(), nil, execution.DesiredStateConfirmation{}, nil, internal))}
		var out bytes.Buffer
		if err := WriteReport(&out, records); err != nil {
			t.Fatalf("WriteReport() error = %v", err)
		}
		if want := "  example/project-a: not attempted\n" + stoppedLine; out.String() != want {
			t.Errorf("WriteReport() wrote %q, want %q", out.String(), want)
		}
	})

	t.Run("internal error while sending shows the update as unknown and the retry note", func(t *testing.T) {
		records := []execution.RepositoryRecord{repositoryOf(a, execution.NewChangeRecord(allowAutoMergeChange(), []execution.OperationRecord{started(github.UpdateUnknown)}, execution.DesiredStateConfirmation{}, nil, internal))}
		var out bytes.Buffer
		if err := WriteReport(&out, records); err != nil {
			t.Fatalf("WriteReport() error = %v", err)
		}
		want := "  example/project-a: failed\n    Update request: unknown\n    Desired state: not checked\n" + stoppedLine + "\n" +
			"Note: No automatic retry was performed. Run reco plan to see the remaining changes.\n"
		if out.String() != want {
			t.Errorf("WriteReport() wrote %q, want %q", out.String(), want)
		}
	})

	// 観測が作らない、観測不能の理由と管理設定の組は、変更結果の組み立てを止める
	t.Run("repository whose result cannot be built is replaced by the internal error line and the others are still written", func(t *testing.T) {
		broken := toSelectedRecord(execution.ConfirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UnverifiableExistenceUnknown, toSelectedChange().ManagedSettings[0].Desired), started(github.UpdateSucceeded), started(github.UpdateSucceeded))
		records := []execution.RepositoryRecord{
			repositoryOf(a, completedRecord(allowAutoMergeChange())),
			repositoryOf(b, broken),
		}
		var out bytes.Buffer
		err := WriteReport(&out, records)
		if err == nil || !strings.Contains(err.Error(), b.String()) {
			t.Errorf("WriteReport() error = %v, want an error naming %s", err, b)
		}
		want := "  example/project-a: completed\n" +
			"  example/project-b\n    Internal error: reco could not show this result because of a bug in reco; the error output shows the details" + reportRequest + "\n\n" +
			"Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
		if out.String() != want {
			t.Errorf("WriteReport() wrote %q, want %q", out.String(), want)
		}
	})
}

// TestRepositoriesError は、宣言順で最初の完了以外の変更結果だけを error にし、停止した対象リポジトリの error を足さない規則を確かめる。
//
//trace:checks FR-013 INV-005
func TestRepositoriesError(t *testing.T) {
	first, second, third := mustReference(t, "owner/first"), mustReference(t, "owner/second"), mustReference(t, "owner/third")
	rejected := recordOf(allowAutoMergeChange(), rejectedWith(http.StatusForbidden, observation.ErrForbidden))
	valueChanged := recordOf(allowAutoMergeChange(), notStarted(execution.ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))))

	t.Run("complete and no change needed have no error", func(t *testing.T) {
		records := []execution.RepositoryRecord{repositoryOf(first, completedRecord(allowAutoMergeChange())), repositoryOf(second)}
		if err := RepositoriesError(records); err != nil {
			t.Errorf("RepositoriesError() = %v, want nil", err)
		}
	})

	t.Run("failure after no change needed wraps its cause and does not name the stopped repository", func(t *testing.T) {
		records := []execution.RepositoryRecord{
			repositoryOf(first),
			repositoryOf(second, rejected),
			repositoryOf(third, stoppedRecord(deleteBranchOnMergeChange())),
		}
		err := RepositoriesError(records)
		if !errors.Is(err, observation.ErrForbidden) {
			t.Errorf("RepositoriesError() = %v, want it to wrap %v", err, observation.ErrForbidden)
		}
		if err == nil || !strings.Contains(err.Error(), string(setting.AllowAutoMerge)) {
			t.Errorf("RepositoriesError() = %v, want it to name %q", err, setting.AllowAutoMerge)
		}
		if err != nil && strings.Contains(err.Error(), string(setting.DeleteBranchOnMerge)) {
			t.Errorf("RepositoriesError() = %v, want it not to name the stopped %q", err, setting.DeleteBranchOnMerge)
		}
	})

	t.Run("internal error without a cause is wrapped", func(t *testing.T) {
		internal := errors.New("internal error: broken")
		records := []execution.RepositoryRecord{repositoryOf(first, execution.NewChangeRecord(allowAutoMergeChange(), nil, execution.DesiredStateConfirmation{}, nil, internal))}
		if err := RepositoriesError(records); !errors.Is(err, internal) {
			t.Errorf("RepositoriesError() = %v, want it to wrap %v", err, internal)
		}
	})

	// 観測が作らない、観測不能の理由と管理設定の組は、error の文言を組み立てる途中で止まる
	t.Run("record whose error cannot be built returns an error instead of stopping", func(t *testing.T) {
		broken := toSelectedRecord(execution.ConfirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UnverifiableExistenceUnknown, toSelectedChange().ManagedSettings[0].Desired), started(github.UpdateSucceeded), started(github.UpdateSucceeded))
		records := []execution.RepositoryRecord{repositoryOf(first, broken)}
		if err := RepositoriesError(records); err == nil {
			t.Error("RepositoriesError() = nil, want an error")
		}
	})

	t.Run("precondition failure without a cause names its own repository", func(t *testing.T) {
		records := []execution.RepositoryRecord{
			repositoryOf(first, completedRecord(allowAutoMergeChange())),
			repositoryOf(second, valueChanged),
		}
		err := RepositoriesError(records)
		if err == nil || !strings.Contains(err.Error(), second.String()) || strings.Contains(err.Error(), first.String()) {
			t.Errorf("RepositoriesError() = %v, want an error naming %s and not %s", err, second, first)
		}
	})
}

// toSelectedRecord は、toSelectedChange の更新操作の記録が operations の記録。
func toSelectedRecord(confirmation execution.DesiredStateConfirmation, operations ...execution.OperationRecord) execution.ChangeRecord {
	return confirmedRecord(toSelectedChange(), confirmation, operations...)
}

// allowedActionsMismatch と selectedActionsMismatch は、toSelectedChange の期待状態の管理設定が、更新後に期待値と異なる値で観測された不一致。
var (
	allowedActionsMismatch = execution.MismatchedSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll),
	}
	selectedActionsMismatch = execution.MismatchedSetting{
		Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{}),
	}
)

// toSelectedMismatchRecord は、toSelectedChange の更新操作の記録が operations で、期待状態のうち mismatched だけが一致しなかった記録。
func toSelectedMismatchRecord(mismatched execution.MismatchedSetting, operations ...execution.OperationRecord) execution.ChangeRecord {
	return toSelectedRecord(execution.ConfirmationMismatched([]execution.MismatchedSetting{mismatched}), operations...)
}

// mismatchedRecord は、期待状態が一つの change の更新操作の記録が operations で、更新後に observed を観測して一致しなかった記録。
func mismatchedRecord(change changeplan.LogicalChange, observed setting.Value, operations ...execution.OperationRecord) execution.ChangeRecord {
	mismatched := []execution.MismatchedSetting{{Unit: change.ManagedSettings[0].Unit, Observed: observed}}
	return confirmedRecord(change, execution.ConfirmationMismatched(mismatched), operations...)
}

// updateRequestRows は、toSelectedChange の2つの更新操作の結果を、リポジトリの行の下の字下げで示す行。
func updateRequestRows(first, second string) string {
	return "    Update request (actions.permissions.allowed_actions): " + first + "\n" +
		"    Update request (actions.permissions.selected_actions): " + second + "\n"
}

// TestWriteReport_Environments は、Environment の作成と方式の変更の変更結果の表示を確かめる。
//
//trace:checks FR-013 QR-002
func TestWriteReport_Environments(t *testing.T) {
	target := mustReference(t, "owner/repo")
	creation := creationWithModeChange(t, "production", setting.DeploymentBranchPolicyProtectedBranches)
	staging := modeChange(t, "staging", observedEnvironment(7, "Staging", setting.DeploymentBranchPolicyAll), setting.DeploymentBranchPolicyProtectedBranches)
	succeeded := started(github.UpdateSucceeded)
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name    string
		records []execution.ChangeRecord
		want    string
	}{
		{
			name:    "creation with an environment created since approval names the environment",
			records: []execution.ChangeRecord{recordOf(creation, notStarted(execution.ChangedPrecondition(setting.EnvironmentUnit(mustEnvironmentName(t, "production")))))},
			want:    "  owner/repo: not attempted\n    Precondition: environments.production changed since approval\n",
		},
		{
			name: "mode change with only the mode changed names the mode",
			records: []execution.ChangeRecord{recordOf(staging,
				notStarted(execution.ChangedPrecondition(setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "staging")))))},
			want: "  owner/repo: not attempted\n    Precondition: environments.staging.deployment_branch_policy changed since approval\n",
		},
		{
			name: "creation completed and a mode change with a changed protection are named by the declared spelling",
			records: []execution.ChangeRecord{
				completedRecord(creation),
				execution.NewChangeRecord(staging, []execution.OperationRecord{succeeded}, execution.ConfirmationMatched(),
					[]execution.UnexpectedOutsideChange{waitTimerOutsideChange(t, "staging", 30, 0)}, nil),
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
			records: []execution.ChangeRecord{confirmedRecord(staging, execution.ConfirmationUnavailable(staging.ManagedSettings[0].Unit, observation.ParentExistence(setting.EnvironmentResource), staging.ManagedSettings[0].Desired), succeeded)},
			want:    "  owner/repo: failed\n    Update request: succeeded\n    Desired state: not in effect (the environment does not exist)\n\n" + rollbackNote,
		},
		{
			name:    "creation whose existence cannot be determined after the update is not confirmed",
			records: []execution.ChangeRecord{confirmedRecord(creation, execution.ConfirmationUnavailable(creation.ManagedSettings[0].Unit, observation.UnverifiableExistenceUnknown, creation.ManagedSettings[0].Desired), succeeded)},
			want:    "  owner/repo: failed\n    Update request: succeeded\n    Desired state: " + wantEnvironmentExistenceUnknown + "\n\n" + rollbackNote,
		},
		{
			name:    "creation absent after the update does not match",
			records: []execution.ChangeRecord{mismatchedRecord(creationChange(t, "production"), setting.Absent(), succeeded)},
			want:    "  owner/repo: failed\n    Update request: succeeded\n    Desired state: does not match\n\n" + rollbackNote,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := WriteReport(&out, []execution.RepositoryRecord{repositoryOf(target, tc.records...)}); err != nil {
				t.Fatalf("WriteReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("WriteReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteReport_DeploymentPatterns は、個別パターンを一つずつ取り除き、加える論理的な設定変更の変更結果の表示を確かめる。
//
//trace:checks FR-013 QR-002
func TestWriteReport_DeploymentPatterns(t *testing.T) {
	target := mustReference(t, "owner/repo")
	main, release, version := branchPattern("main"), branchPattern("release/*"), tagPattern("v*")
	approvedAll := observedEnvironment(7, "production", setting.DeploymentBranchPolicyAll)
	existence := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	policy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "production"))
	succeeded := started(github.UpdateSucceeded)
	changed := func(unit setting.Unit) execution.OperationRecord {
		return notStarted(execution.ChangedPrecondition(unit))
	}
	policyMismatched := execution.ConfirmationMismatched([]execution.MismatchedSetting{
		{Unit: policy, Observed: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))},
	})
	rollbackNote := "Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"

	cases := []struct {
		name    string
		records []execution.ChangeRecord
		want    string
	}{
		{
			name: "addition rejected after the mode update shows each addition with a different outcome on its own line",
			records: []execution.ChangeRecord{confirmedRecord(
				deploymentPatternsChange(t, "production", approvedAll, selectedPolicy(main, release, version)),
				policyMismatched,
				succeeded, succeeded, rejectedWith(http.StatusForbidden, observation.ErrForbidden))},
			want: "  owner/repo: failed\n" +
				"    Update request (environments.production.deployment_branch_policy): succeeded\n" +
				"    Update request (patterns to add [branch \"main\"]): succeeded\n" +
				"    Update request (patterns to add [branch \"release/*\"]): rejected\n" +
				"    Update request (patterns to add [tag \"v*\"]): not started\n" +
				"    Desired state: does not match\n\n" + rollbackNote,
		},
		{
			name: "additions not started after removals show one line for each direction and the precondition after the additions",
			records: []execution.ChangeRecord{confirmedRecord(
				deploymentPatternsChange(t, "production",
					selectedEnvironment(7, "production", []setting.DeploymentPattern{branchPattern("feature/*"), branchPattern("old/*")}, 11, 12), selectedPolicy(release, version)),
				policyMismatched,
				succeeded, succeeded, changed(policy))},
			want: "  owner/repo: failed\n" +
				"    Update request (patterns to remove [branch \"feature/*\", branch \"old/*\"]): succeeded\n" +
				"    Update request (patterns to add [branch \"release/*\", tag \"v*\"]): not started\n" +
				"    Precondition: environments.production.deployment_branch_policy is not the value expected after the preceding update\n" +
				"    Desired state: does not match\n\n" + rollbackNote,
		},
		{
			name: "removal not started by the precondition shows the precondition after its removal line and before the additions",
			records: []execution.ChangeRecord{confirmedRecord(
				deploymentPatternsChange(t, "production",
					selectedEnvironment(7, "production", []setting.DeploymentPattern{branchPattern("a"), branchPattern("b"), branchPattern("c")}, 1, 2, 3),
					selectedPolicy(branchPattern("d"), branchPattern("e"))),
				policyMismatched,
				succeeded, changed(policy))},
			want: "  owner/repo: failed\n" +
				"    Update request (patterns to remove [branch \"a\"]): succeeded\n" +
				"    Update request (patterns to remove [branch \"b\", branch \"c\"]): not started\n" +
				"    Precondition: environments.production.deployment_branch_policy is not the value expected after the preceding update\n" +
				"    Update request (patterns to add [branch \"d\", branch \"e\"]): not started\n" +
				"    Desired state: does not match\n\n" + rollbackNote,
		},
		{
			name: "addition of unknown outcome after a creation is named by the environment and its policy once",
			records: []execution.ChangeRecord{
				completedRecord(allowAutoMergeChange()),
				confirmedRecord(creationWithPatternsChange(t, "production", selectedPolicy(main, version)),
					policyMismatched,
					succeeded, started(github.UpdateUnknown)),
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
			records: []execution.ChangeRecord{confirmedRecord(
				creationWithPatternsChange(t, "production", selectedPolicy(main, version)),
				execution.ConfirmationMismatched([]execution.MismatchedSetting{{Unit: existence, Observed: setting.Absent()}}),
				succeeded, succeeded, changed(existence))},
			want: "  owner/repo: failed\n" +
				"    Update request (environments.production): succeeded\n" +
				"    Update request (patterns to add [branch \"main\"]): succeeded\n" +
				"    Update request (patterns to add [tag \"v*\"]): not started\n" +
				"    Precondition: environments.production is not the environment expected after the preceding update\n" +
				"    Desired state: does not match (environments.production)\n\n" + rollbackNote,
		},
		{
			name: "existing environment changed before a later update is shown as changed since approval",
			records: []execution.ChangeRecord{confirmedRecord(
				deploymentPatternsChange(t, "production",
					selectedEnvironment(7, "production", []setting.DeploymentPattern{branchPattern("feature/*")}, 11), selectedPolicy(release)),
				policyMismatched,
				succeeded, changed(existence))},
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
			if err := WriteReport(&out, []execution.RepositoryRecord{repositoryOf(target, tc.records...)}); err != nil {
				t.Fatalf("WriteReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("WriteReport() wrote %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteReport_RepositoryVariables は、変数の変更結果を名前で示し、値を示さないことを確かめる。
//
//trace:checks INV-005 FR-013
func TestWriteReport_RepositoryVariables(t *testing.T) {
	records := []execution.ChangeRecord{
		completedRecord(variableCreationChange(t, "GO_VERSION", "s3cr3t-created")),
		recordOf(variableValueChange(t, "NODE_VERSION", "s3cr3t-before", "s3cr3t-after"), rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
		stoppedRecord(variableCreationChange(t, "RUBY_VERSION", "s3cr3t-stopped")),
	}
	var out bytes.Buffer
	if err := WriteReport(&out, []execution.RepositoryRecord{repositoryOf(mustReference(t, "owner/repo"), records...)}); err != nil {
		t.Fatalf("WriteReport() error = %v", err)
	}
	want := "  owner/repo\n" +
		"    actions.variables.GO_VERSION: completed\n" +
		"    actions.variables.NODE_VERSION: failed\n      Update request: rejected\n      Desired state: not checked\n" +
		"    actions.variables.RUBY_VERSION: not attempted\n      Stopped: a preceding change did not complete\n" +
		"\nNote: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
	if out.String() != want {
		t.Errorf("WriteReport() wrote %q, want %q", out.String(), want)
	}
}

// TestWriteReport_RepositoryVariableDeletions は、削除の変更結果も名前だけで示し、失われる値を示さないことを確かめる。
// 論理的な設定変更を管理設定の名前で示すことは表示仕様の apply に従う。
//
//trace:checks INV-005 FR-013 QR-002
func TestWriteReport_RepositoryVariableDeletions(t *testing.T) {
	changed := setting.RepositoryVariableUnit(mustVariableName(t, "OLD_FLAG"))
	records := []execution.ChangeRecord{
		completedRecord(variableDeletionChange(t, "LEGACY", "s3cr3t-deleted")),
		recordOf(variableDeletionChange(t, "OLD_FLAG", "s3cr3t-approved"), notStarted(execution.ChangedPrecondition(changed))),
	}
	var out bytes.Buffer
	if err := WriteReport(&out, []execution.RepositoryRecord{repositoryOf(mustReference(t, "owner/repo"), records...)}); err != nil {
		t.Fatalf("WriteReport() error = %v", err)
	}
	want := "  owner/repo\n" +
		"    actions.variables.LEGACY: completed\n" +
		"    actions.variables.OLD_FLAG: not attempted\n      Precondition: actions.variables.OLD_FLAG changed since approval\n" +
		"\nNote: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n"
	if out.String() != want {
		t.Errorf("WriteReport() wrote %q, want %q", out.String(), want)
	}
}

// TestWriteReport_EnvironmentVariables は、Environment Variable の変更結果を Environment と変数の名前で示すことを確かめる。
//
//trace:checks FR-013 INV-005 QR-002
func TestWriteReport_EnvironmentVariables(t *testing.T) {
	target := mustReference(t, "example/project-a")
	region := setting.EnvironmentVariableUnit(mustEnvironmentName(t, "production"), mustVariableName(t, "REGION"))
	cases := []struct {
		name    string
		records []execution.ChangeRecord
		want    string
	}{
		{
			name: "variables after a rejected creation of their environment are not attempted",
			records: []execution.ChangeRecord{
				recordOf(creationChange(t, "staging"), rejectedWith(http.StatusUnprocessableEntity, observation.ErrUnprocessable)),
				stoppedRecord(createdEnvironmentVariableChange(t, "staging", "REGION", "ap-northeast-1")),
				stoppedRecord(createdEnvironmentVariableChange(t, "staging", "DEBUG", "true")),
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
			records: []execution.ChangeRecord{recordOf(
				environmentVariableValueChange(t, "production",
					observedEnvironment(7, "Production", setting.DeploymentBranchPolicyAll).WithVariables(variables(observation.Variable{Name: "REGION", Value: "us-east-1"})),
					"REGION", "us-east-1", "ap-northeast-1"),
				notStarted(execution.ChangedPrecondition(region)))},
			want: "  example/project-a: not attempted\n    Precondition: environments.production.variables.REGION changed since approval\n",
		},
		{
			// 基準は承認時の観測ではなく、先行する論理的な設定変更による作成のため、承認のあとの変化とは示さない
			name: "variable in an environment created by a preceding change and replaced since names the environment as not expected after the preceding update",
			records: []execution.ChangeRecord{
				completedRecord(creationChange(t, "staging")),
				recordOf(createdEnvironmentVariableChange(t, "staging", "REGION", "ap-northeast-1"),
					notStarted(execution.ChangedPrecondition(setting.EnvironmentUnit(mustEnvironmentName(t, "staging"))))),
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
			records: []execution.ChangeRecord{confirmedRecord(
				environmentCreationWithAbsentVariableChange(t, "staging", "DEBUG"),
				execution.ConfirmationMismatched([]execution.MismatchedSetting{
					{Unit: setting.EnvironmentVariableUnit(mustEnvironmentName(t, "staging"), mustVariableName(t, "DEBUG")), Observed: setting.VariableValue("x")},
				}),
				started(github.UpdateSucceeded))},
			want: "  example/project-a: failed\n" +
				"    Update request: succeeded\n" +
				"    Desired state: does not match (environments.staging.variables.DEBUG)\n" +
				"\nNote: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := WriteReport(&out, []execution.RepositoryRecord{repositoryOf(target, tc.records...)}); err != nil {
				t.Fatalf("WriteReport() error = %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("WriteReport() wrote %q, want %q", out.String(), tc.want)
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
		mismatched []execution.MismatchedSetting
		want       string
	}{
		{
			name: "two mismatched settings of a bundle are joined in order", change: mergeMethodSwapChange(t),
			mismatched: []execution.MismatchedSetting{
				{Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge), Observed: setting.BoolValue(false)},
				{Unit: setting.RepositorySettingUnit(setting.AllowMergeCommit), Observed: setting.BoolValue(true)},
			},
			want: "does not match (general.allow_squash_merge, general.allow_merge_commit)",
		},
		{
			// 行の名前が管理設定を示すため
			name: "mismatch of a single setting change is not named", change: allowAutoMergeChange(),
			mismatched: []execution.MismatchedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: setting.BoolValue(false)}},
			want:       "does not match",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := confirmedRecord(tc.change, execution.ConfirmationMismatched(tc.mismatched))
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
			if got, want := updateRequestLabel(tc.operation, settingdef.SentWholeValue, nil), "environments.production.variables.REGION"; got != want {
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
			if got := updateRequestLabel(tc.operation, settingdef.SentWholeValue, nil); got != tc.want {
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
	if got, want := updateRequestLabel(operation, settingdef.SentWholeValue, nil), "environments.production"; got != want {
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
			if got, want := updateRequestLabel(tc.operation, settingdef.SentWholeValue, nil), "rulesets.protect"; got != want {
				t.Errorf("updateRequestLabel() = %q, want %q", got, want)
			}
		})
	}
}

// TestLabels_ValueOutsideTheEnumerationPanics は、列挙に足した値を表示に足し忘れたとき、ほかの値の表示で黙って示さずに止まることを確かめる。
func TestLabels_ValueOutsideTheEnumerationPanics(t *testing.T) {
	cases := []struct {
		name  string
		label func()
	}{
		{name: "change result", label: func() { resultLabel(execution.ChangeResult(len(execution.ChangeResults()))) }},
		{name: "update outcome", label: func() { updateOutcomeText(github.UpdateRejected + 1) }},
	}
	for _, tc := range cases {
		t.Run(tc.name+" panics", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("did not panic")
				}
			}()
			tc.label()
		})
	}
}

func TestUpdateRequestLabel_UndefinedSentPartPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("updateRequestLabel() did not panic")
		}
	}()
	updateRequestLabel(changeplan.UpdateOperation{}, settingdef.SentPart(0), nil)
}
