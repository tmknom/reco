package execution

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestChangeRecord_PossibleCauses_Mismatch は、更新操作がすべて成功したあとの不一致に原因の候補を添える設定と条件を確かめる。
// 更新操作の成否が不明なときに添えないことは表示仕様に従う。
//
//trace:checks FR-013
func TestChangeRecord_PossibleCauses_Mismatch(t *testing.T) {
	succeeded := []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateSucceeded}}
	// mismatchedRecord は、期待状態が一つの change で、更新後に observed を観測して一致しなかった記録。
	mismatchedRecord := func(change changeplan.LogicalChange, observed setting.Value, operations ...OperationRecord) ChangeRecord {
		mismatched := []MismatchedSetting{{Unit: change.ManagedSettings[0].Unit, Observed: observed}}
		return ChangeRecord{change: change, operations: operations, confirmation: ConfirmationMismatched(mismatched)}
	}
	defaultSetupMismatch := func(mismatched setting.Key) ChangeRecord {
		return ChangeRecord{
			change:     defaultSetupChange(setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel),
			operations: succeeded,
			confirmation: ConfirmationMismatched([]MismatchedSetting{{
				Unit: setting.RepositorySettingUnit(mismatched), Observed: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured),
			}}),
		}
	}
	enableWiki := singleUpdate(setting.HasWiki, setting.BoolValue(true), basesOf(setting.HasWiki, setting.BoolValue(false)))
	deletion := environmentDeletionChange(t, "production", deletableEnvironment(7, "production"))
	on, off := true, false
	subject := func(immutable bool) setting.Value {
		return setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: &immutable})
	}
	mutableSubject := singleUpdate(setting.OIDCSubject, subject(off), basesOf(setting.OIDCSubject, subject(on)))
	reviewers := reviewersChange(t, "staging", observedEnvironment(7, "staging", setting.DeploymentBranchPolicyAll), reviewerSet(1, 2))
	cases := []struct {
		name   string
		record ChangeRecord
		want   settingdef.PossibleCauseKind
		wantOK bool
	}{
		{
			name:   "allow_auto_merge mismatch after a successful update has the auto-merge cause",
			record: mismatchedRecord(allowAutoMergeChange(), setting.BoolValue(false), succeeded...),
			want:   settingdef.CauseAutoMergeUnavailable, wantOK: true,
		},
		{
			name:   "allow_auto_merge false mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.AllowAutoMerge, setting.BoolValue(false), basesOf(setting.AllowAutoMerge, setting.BoolValue(true))), setting.BoolValue(true), succeeded...),
		},
		{
			name:   "has_wiki true mismatch after a successful update has the wiki cause",
			record: mismatchedRecord(enableWiki, setting.BoolValue(false), succeeded...),
			want:   settingdef.CauseWikiUnavailable, wantOK: true,
		},
		{
			// GitHub Free の非公開リポジトリで Wiki を利用できないことでは、false にする更新の不一致を説明できない
			name:   "has_wiki false mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.HasWiki, setting.BoolValue(false), basesOf(setting.HasWiki, setting.BoolValue(true))), setting.BoolValue(true), succeeded...),
		},
		{
			name:   "has_issues true mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.HasIssues, setting.BoolValue(true), basesOf(setting.HasIssues, setting.BoolValue(false))), setting.BoolValue(false), succeeded...),
		},
		{
			name:   "mismatch of another setting has no possible cause",
			record: mismatchedRecord(deleteBranchOnMergeChange(), setting.BoolValue(false), succeeded...),
		},
		{
			name:   "environment found after a successful deletion has the recreation cause",
			record: mismatchedRecord(deletion, setting.Present(), succeeded...),
			want:   settingdef.CauseEnvironmentCreatedByWorkflow, wantOK: true,
		},
		{
			// ワークフローが作るのは Environment だけで、ほかのリポジトリリソースの削除の不一致は説明できない
			name:   "ruleset found after a successful deletion has no possible cause",
			record: mismatchedRecord(rulesetDeletionChange(t, "protect"), setting.Present(), succeeded...),
		},
		{
			// 作成のあとに存在しないことは、ワークフローが Environment を作ることでは説明できない
			name:   "environment creation mismatch has no possible cause",
			record: mismatchedRecord(creationChange(t, "production"), setting.Absent(), succeeded...),
		},
		{
			name: "environment deletion not confirmed after a successful update has no possible cause",
			record: ChangeRecord{
				change: deletion, operations: succeeded,
				confirmation: ConfirmationUnavailable(deletion.ManagedSettings[0].Unit, observation.UnverifiableExistenceUnknown, deletion.ManagedSettings[0].Desired),
			},
		},
		{
			name:   "default setup mismatch of the languages under the state has the processing cause",
			record: defaultSetupMismatch(setting.DefaultSetupLanguages),
			want:   settingdef.CauseProcessingNotFinished, wantOK: true,
		},
		{
			name:   "default setup mismatch of the query suite under the state has the processing cause",
			record: defaultSetupMismatch(setting.DefaultSetupQuerySuite),
			want:   settingdef.CauseProcessingNotFinished, wantOK: true,
		},
		{
			name:   "default setup mismatch of the threat model under the state has the processing cause",
			record: defaultSetupMismatch(setting.DefaultSetupThreatModel),
			want:   settingdef.CauseProcessingNotFinished, wantOK: true,
		},
		{
			// 状態は構成の途中でも直後に反映されるため、状態だけの不一致は構成の検証の実行では説明できない
			name:   "default setup mismatch of the state alone has no possible cause",
			record: defaultSetupMismatch(setting.DefaultSetupState),
		},
		{
			// 条件は観測値と期待値の組で決まるため、記録が持つ更新後の観測値と、期待状態の期待値をこの順で渡すことを確かめる
			name:   "oidc subject kept immutable after a successful update has the enforcement cause",
			record: mismatchedRecord(mutableSubject, subject(on), succeeded...),
			want:   settingdef.CauseImmutableSubjectEnforced, wantOK: true,
		},
		{
			name:   "reviewers dropped after a successful update have the dropped reviewers cause",
			record: mismatchedRecord(reviewers, setting.ReviewerSetValue(reviewerSet(1)), succeeded...),
			want:   settingdef.CauseIneligibleReviewersDropped, wantOK: true,
		},
		{
			name:   "mismatch after an unknown outcome has no possible cause",
			record: mismatchedRecord(enableWiki, setting.BoolValue(false), OperationRecord{precondition: HeldPrecondition(), update: github.UpdateUnknown}),
		},
		{
			name:   "unconfirmed state after a successful update has no possible cause",
			record: ChangeRecord{change: allowAutoMergeChange(), operations: succeeded, confirmation: ConfirmationObservationFailed(OperationFailure{err: observation.ErrUnexpectedResponse})},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var want []settingdef.PossibleCauseKind
			if tc.wantOK {
				want = []settingdef.PossibleCauseKind{tc.want}
			}
			if got := tc.record.PossibleCauses(); !slices.Equal(got, want) {
				t.Errorf("PossibleCauses() = %v, want %v", got, want)
			}
		})
	}
}

// TestChangeRecord_PossibleCauses_Rejection は、拒否された更新操作の候補を、拒否された更新操作とその応答から導くつなぎ目を確かめる。
// どの候補を添えるかの規則は rejectionCauses のテストが確かめる。
//
//trace:checks FR-013
func TestChangeRecord_PossibleCauses_Rejection(t *testing.T) {
	rejectedWith := func(status int, kind error) OperationRecord {
		return NewOperationRecord(HeldPrecondition(), github.UpdateRejected, OperationFailure{err: fmt.Errorf("update owner/repo: %w", &github.UpdateRejection{Status: status, Err: kind})})
	}
	// wikiThenLanguages は、Wiki を有効にする更新操作のあとに Default setup の言語だけを送る更新操作を続ける論理的な設定変更。
	// 後続の拒否の候補が、先行する更新操作ではなく後続の更新操作から導かれることを確かめるために使う。
	wikiThenLanguages := changeplan.LogicalChange{Operations: []changeplan.UpdateOperation{
		{
			Endpoint:   settingdef.All().UpdateEndpointOf(setting.HasWiki),
			SentValues: []settingdef.SentValue{settingdef.SendValue(setting.RepositorySettingUnit(setting.HasWiki), setting.BoolValue(true))},
		},
		defaultSetupChange(setting.DefaultSetupLanguages).Operations[0],
	}}
	cases := []struct {
		name   string
		record ChangeRecord
		want   []settingdef.PossibleCauseKind
	}{
		{
			name: "second rejected update has the causes of its own operation",
			record: ChangeRecord{
				change:     wikiThenLanguages,
				operations: []OperationRecord{started(github.UpdateSucceeded), rejectedWith(http.StatusUnprocessableEntity, observation.ErrUnprocessable)},
			},
			want: []settingdef.PossibleCauseKind{
				settingdef.CauseDefaultSetupLanguageNotAccepted, settingdef.CauseDefaultSetupNeedsActions, settingdef.CausePrerequisiteNotSatisfied,
			},
		},
		{
			// ポリシーを selected にする先行する更新操作が成功しているため、後続の拒否を前提の設定の変化では説明しない
			name: "prerequisite set by the preceding successful update is not a cause",
			record: ChangeRecord{
				change:     toSelectedChange(),
				operations: []OperationRecord{started(github.UpdateSucceeded), rejectedWith(http.StatusConflict, observation.ErrConflict)},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.record.PossibleCauses(); !slices.Equal(got, tc.want) {
				t.Errorf("PossibleCauses() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRejectionCauses は、拒否された更新操作に添える原因の候補の規則を、テスト用の事実で確かめる。
func TestRejectionCauses(t *testing.T) {
	configuredValue := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	configured := settingdef.RequiresValue(configuredValue)
	notConfigured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)
	unprocessable := http.StatusUnprocessableEntity
	d := settingdef.Definitions{
		RejectionCauses: []settingdef.RejectionCause{
			settingdef.RejectedBecause(settingdef.EndpointCodeScanningDefaultSetup, unprocessable, settingdef.CauseDefaultSetupNeedsActions),
			settingdef.RejectedBecause(settingdef.EndpointCodeScanningDefaultSetup, unprocessable, settingdef.CauseDefaultSetupLanguageNotAccepted).OnlyWhenSending(setting.DefaultSetupLanguages),
			settingdef.RejectedBecause(settingdef.EndpointEnvironment, unprocessable, settingdef.CauseNoEligibleReviewer),
		},
		UpdatePrerequisites: []settingdef.UpdatePrerequisite{
			settingdef.RejectedWithout(setting.DefaultSetupLanguages, setting.DefaultSetupState, configured, unprocessable),
			settingdef.RejectedWithout(setting.DefaultSetupQuerySuite, setting.DefaultSetupState, configured, unprocessable),
			// defaultSetupChange は構成済みの値を送るため、この前提が要る遷移には当たらない
			settingdef.RejectedWithout(setting.DefaultSetupThreatModel, setting.DefaultSetupState, configured, unprocessable).OnlyWhenDesired(notConfigured),
			settingdef.UnchangedWithout(setting.DefaultSetupState, setting.DefaultSetupLanguages, configuredValue),
			// 個別パターンの送る値は値を持たないため、この前提が要る遷移かを判定できない
			settingdef.RejectedWithout(setting.EnvironmentDeploymentBranchPolicy, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers(), unprocessable),
		},
		UpdateEndpointContracts: []settingdef.UpdateEndpointContract{
			{Endpoint: settingdef.EndpointCodeScanningDefaultSetup, RejectsMissingDestination: true},
			{Endpoint: settingdef.EndpointEnvironment},
			{Endpoint: settingdef.EndpointDeploymentPatternAddition},
		},
	}
	production := mustEnvironmentName(t, "production")
	pattern := changeplan.UpdateOperation{
		Endpoint:   settingdef.DeploymentPatternAdditionEndpoint(production),
		SentValues: []settingdef.SentValue{settingdef.SendDeploymentPattern(setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), setting.DeploymentPattern{})},
	}
	defaultSetup := func(keys ...setting.Key) changeplan.UpdateOperation {
		return defaultSetupChange(keys...).Operations[0]
	}
	environment := changeplan.UpdateOperation{Endpoint: settingdef.EnvironmentEndpoint(production)}
	cases := []struct {
		name      string
		operation changeplan.UpdateOperation
		// preceding は、拒否された更新操作より前に成功した、同じ論理的な設定変更の更新操作。
		preceding []changeplan.UpdateOperation
		status    int
		want      []settingdef.PossibleCauseKind
	}{
		{
			name: "facts come in their order, then the prerequisite not sent in the same request", operation: defaultSetup(setting.DefaultSetupLanguages), status: unprocessable,
			want: []settingdef.PossibleCauseKind{settingdef.CauseDefaultSetupNeedsActions, settingdef.CauseDefaultSetupLanguageNotAccepted, settingdef.CausePrerequisiteNotSatisfied},
		},
		{
			name: "prerequisite sent in the same request is not a cause", operation: defaultSetup(setting.DefaultSetupState, setting.DefaultSetupLanguages), status: unprocessable,
			want: []settingdef.PossibleCauseKind{settingdef.CauseDefaultSetupNeedsActions, settingdef.CauseDefaultSetupLanguageNotAccepted},
		},
		{
			name: "prerequisite sent by a preceding successful update is not a cause", operation: defaultSetup(setting.DefaultSetupLanguages),
			preceding: []changeplan.UpdateOperation{defaultSetup(setting.DefaultSetupState)}, status: unprocessable,
			want: []settingdef.PossibleCauseKind{settingdef.CauseDefaultSetupNeedsActions, settingdef.CauseDefaultSetupLanguageNotAccepted},
		},
		{
			name: "two settings with the same prerequisite add its cause once", operation: defaultSetup(setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite), status: unprocessable,
			want: []settingdef.PossibleCauseKind{settingdef.CauseDefaultSetupNeedsActions, settingdef.CauseDefaultSetupLanguageNotAccepted, settingdef.CausePrerequisiteNotSatisfied},
		},
		{
			name: "prerequisite for another desired value is not a cause", operation: defaultSetup(setting.DefaultSetupThreatModel), status: unprocessable,
			want: []settingdef.PossibleCauseKind{settingdef.CauseDefaultSetupNeedsActions},
		},
		{
			name: "prerequisite answered by an unchanged success is not a cause", operation: defaultSetup(setting.DefaultSetupState), status: unprocessable,
			want: []settingdef.PossibleCauseKind{settingdef.CauseDefaultSetupNeedsActions},
		},
		{
			name: "404 to an endpoint rejecting a missing destination has the removed destination cause", operation: defaultSetup(setting.DefaultSetupThreatModel), status: http.StatusNotFound,
			want: []settingdef.PossibleCauseKind{settingdef.CauseDestinationRemoved},
		},
		{
			name: "404 to an endpoint not rejecting a missing destination has no cause", operation: environment, status: http.StatusNotFound,
		},
		{
			name: "deployment pattern without a value is not judged by a prerequisite", operation: pattern, status: unprocessable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rejectionCauses(append(slices.Clone(tc.preceding), tc.operation), tc.status, d); !slices.Equal(got, tc.want) {
				t.Errorf("rejectionCauses() = %v, want %v", got, tc.want)
			}
		})
	}
}

// defaultSetupChange は、keys の Default setup の設定を一つの更新操作でまとめて送る論理的な設定変更。期待値は候補の判定に使わないため、どれも構成済みの状態の値にする。
func defaultSetupChange(keys ...setting.Key) changeplan.LogicalChange {
	var desired []configuration.ManagedSetting
	for _, key := range keys {
		desired = append(desired, configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(key), Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)})
	}
	var sent []settingdef.SentValue
	for _, s := range desired {
		sent = append(sent, settingdef.SendValue(s.Unit, s.Desired))
	}
	return changeplan.LogicalChange{ManagedSettings: desired, Operations: []changeplan.UpdateOperation{{Endpoint: settingdef.All().UpdateEndpointOf(setting.DefaultSetupState), SentValues: sent}}}
}
