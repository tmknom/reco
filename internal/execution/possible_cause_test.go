package execution

import (
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestChangeRecord_PossibleCause は、原因の候補を添える設定と条件を確かめる。更新操作の成否が不明なときに添えないことは表示仕様に従う。
//
//trace:checks FR-013
func TestChangeRecord_PossibleCause(t *testing.T) {
	succeeded := []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateSucceeded}}
	// mismatchedRecord は、change の期待状態がすべて一致しなかった記録。
	mismatchedRecord := func(change changeplan.LogicalChange, operations ...OperationRecord) ChangeRecord {
		return ChangeRecord{change: change, operations: operations, confirmation: ConfirmationMismatched(change.Units())}
	}
	// defaultSetupChange は、keys の Default setup の設定を一つの更新操作でまとめて送る論理的な設定変更。期待値は不一致の判定に使わないため、どれも状態の値にする。
	defaultSetupChange := func(keys ...setting.Key) changeplan.LogicalChange {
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
	defaultSetupMismatch := func(mismatched setting.Key) ChangeRecord {
		return ChangeRecord{
			change:       defaultSetupChange(setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel),
			operations:   succeeded,
			confirmation: ConfirmationMismatched([]setting.Unit{setting.RepositorySettingUnit(mismatched)}),
		}
	}
	enableWiki := singleUpdate(setting.HasWiki, setting.BoolValue(true), basesOf(setting.HasWiki, setting.BoolValue(false)))
	deletion := environmentDeletionChange(t, "production", deletableEnvironment(7, "production"))
	cases := []struct {
		name   string
		record ChangeRecord
		want   settingdef.PossibleCauseKind
		wantOK bool
	}{
		{
			name:   "allow_auto_merge mismatch after a successful update has the auto-merge cause",
			record: mismatchedRecord(allowAutoMergeChange(), succeeded...),
			want:   settingdef.CauseAutoMergeUnavailable, wantOK: true,
		},
		{
			name:   "allow_auto_merge false mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.AllowAutoMerge, setting.BoolValue(false), basesOf(setting.AllowAutoMerge, setting.BoolValue(true))), succeeded...),
		},
		{
			name:   "has_wiki true mismatch after a successful update has the wiki cause",
			record: mismatchedRecord(enableWiki, succeeded...),
			want:   settingdef.CauseWikiUnavailable, wantOK: true,
		},
		{
			// GitHub Free の非公開リポジトリで Wiki を利用できないことでは、false にする更新の不一致を説明できない
			name:   "has_wiki false mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.HasWiki, setting.BoolValue(false), basesOf(setting.HasWiki, setting.BoolValue(true))), succeeded...),
		},
		{
			name:   "has_issues true mismatch has no possible cause",
			record: mismatchedRecord(singleUpdate(setting.HasIssues, setting.BoolValue(true), basesOf(setting.HasIssues, setting.BoolValue(false))), succeeded...),
		},
		{
			name:   "mismatch of another setting has no possible cause",
			record: mismatchedRecord(deleteBranchOnMergeChange(), succeeded...),
		},
		{
			name:   "environment found after a successful deletion has the recreation cause",
			record: mismatchedRecord(deletion, succeeded...),
			want:   settingdef.CauseEnvironmentCreatedByWorkflow, wantOK: true,
		},
		{
			// ワークフローが作るのは Environment だけで、ほかのリポジトリリソースの削除の不一致は説明できない
			name:   "ruleset found after a successful deletion has no possible cause",
			record: mismatchedRecord(rulesetDeletionChange(t, "protect"), succeeded...),
		},
		{
			// 作成のあとに存在しないことは、ワークフローが Environment を作ることでは説明できない
			name:   "environment creation mismatch has no possible cause",
			record: mismatchedRecord(creationChange(t, "production"), succeeded...),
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
			name:   "mismatch after an unknown outcome has no possible cause",
			record: mismatchedRecord(enableWiki, OperationRecord{precondition: HeldPrecondition(), update: github.UpdateUnknown}),
		},
		{
			name:   "unconfirmed state after a successful update has no possible cause",
			record: ChangeRecord{change: allowAutoMergeChange(), operations: succeeded, confirmation: ConfirmationObservationFailed(OperationFailure{err: observation.ErrUnexpectedResponse})},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.record.PossibleCause()
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("PossibleCause() = %v, %t, want %v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
