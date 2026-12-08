package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestCheckBeforeApproval は、承認の前に、書き込みのあとで止まらずに実行できる形の論理的な設定変更だけを通すことを確かめる。
// 更新エンドポイントの契約との照合は TestCheckUpdateOperation が確かめるため、契約どおりの更新操作だけを使う。
func TestCheckBeforeApproval(t *testing.T) {
	autoMerge := setting.RepositorySettingUnit(setting.AllowAutoMerge)
	desired := []configuration.ManagedSetting{{Unit: autoMerge, Desired: setting.BoolValue(true)}}
	operation := UpdateOperation{
		Endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge), SentValues: []settingdef.SentValue{settingdef.SendValue(autoMerge, setting.BoolValue(true))},
		PreconditionBases: []PreconditionBasis{{Unit: autoMerge, AnticipatedValue: AnticipateValue(setting.BoolValue(false))}},
	}
	withoutBases := operation
	withoutBases.PreconditionBases = nil
	withoutValues := operation
	withoutValues.SentValues = nil
	cases := []struct {
		name      string
		change    LogicalChange
		wantPanic bool
	}{
		{name: "change with a desired state and bases passes", change: LogicalChange{ManagedSettings: desired, Operations: []UpdateOperation{operation}}},
		{name: "change without a desired state panics", change: LogicalChange{Operations: []UpdateOperation{operation}}, wantPanic: true},
		{name: "operation without a precondition basis panics", change: LogicalChange{ManagedSettings: desired, Operations: []UpdateOperation{operation, withoutBases}}, wantPanic: true},
		{name: "operation its update endpoint does not take panics", change: LogicalChange{ManagedSettings: desired, Operations: []UpdateOperation{operation, withoutValues}}, wantPanic: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if panicked := recover() != nil; panicked != tc.wantPanic {
					t.Errorf("checkBeforeApproval() panicked = %v, want %v", panicked, tc.wantPanic)
				}
			}()
			checkBeforeApproval(tc.change, settingdef.All())
		})
	}
}

// TestCheckUpdateOperation は、更新操作が承認の前に送れる形かを確かめる changeplan の規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// 送る値が契約に合うかの判定は settingdef の TestDefinitions_CheckSentValues が確かめ、ここではその判定を呼ぶことだけを、契約にない形の一つで確かめる。
// テスト用の事実は、リポジトリの更新エンドポイントが Issues を必須の項目とし、Projects の期待値が Wiki の有効を含む。
// Squash と Rebase のマージ方式は一つの要求で、自動マージと Web コミットのサインオフ必須は順に送るまとめ方である。
// 拒否するケースは、受理されるケースから条件を一つだけ崩して作る。
//
//trace:checks INV-001 INV-002 INV-004 INV-005
func TestCheckUpdateOperation(t *testing.T) {
	repositoryKeys := []setting.Key{
		setting.HasWiki, setting.HasIssues, setting.HasProjects, setting.AllowSquashMerge, setting.AllowRebaseMerge, setting.AllowAutoMerge, setting.WebCommitSignoffRequired,
	}
	definitions := settingdef.Definitions{
		ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasProjects, Implied: setting.HasWiki, Value: setting.BoolValue(true)}},
		ChangeGroupings: []settingdef.ChangeGrouping{
			{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowRebaseMerge}, Requests: settingdef.GroupedInOneRequest},
			{Members: []setting.Key{setting.AllowAutoMerge, setting.WebCommitSignoffRequired}, Requests: settingdef.GroupedInSequentialRequests},
		},
		UpdateEndpointContracts: []settingdef.UpdateEndpointContract{
			{Endpoint: settingdef.EndpointRepository, Accepts: repositoryKeys, Required: []setting.Key{setting.HasIssues}, Sends: settingdef.SentWholeValue},
			{Endpoint: settingdef.EndpointEnvironmentDeletion, Accepts: []setting.Key{setting.EnvironmentResource}, Sends: settingdef.SentWholeValue, Deletes: true},
			{Endpoint: settingdef.EndpointRulesetCreation, Accepts: []setting.Key{setting.RulesetResource}, Sends: settingdef.SentWholeValue},
			{Endpoint: settingdef.EndpointRulesetValueUpdate, Accepts: []setting.Key{setting.RulesetResource}, Sends: settingdef.SentWholeValue},
			{Endpoint: settingdef.EndpointRulesetDeletion, Accepts: []setting.Key{setting.RulesetResource}, Sends: settingdef.SentWholeValue, Deletes: true},
		},
	}
	repository := definitions.UpdateEndpointOf(setting.HasWiki)
	send := func(key setting.Key) settingdef.SentValue {
		return settingdef.SendValue(setting.RepositorySettingUnit(key), setting.BoolValue(true))
	}
	changeOf := func(units ...setting.Unit) LogicalChange {
		var change LogicalChange
		for _, unit := range units {
			change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: unit})
		}
		return change
	}
	changeOfKeys := func(keys ...setting.Key) LogicalChange {
		var units []setting.Unit
		for _, key := range keys {
			units = append(units, setting.RepositorySettingUnit(key))
		}
		return changeOf(units...)
	}
	operation := func(endpoint settingdef.UpdateEndpoint, sent ...settingdef.SentValue) UpdateOperation {
		return UpdateOperation{Endpoint: endpoint, SentValues: sent}
	}
	withBases := func(o UpdateOperation, bases ...PreconditionBasis) UpdateOperation {
		o.PreconditionBases = bases
		return o
	}
	protect := mustRulesetName(t, "protect")
	protectUnit := setting.RulesetUnit(protect)
	protectValue := settingdef.SendValue(protectUnit, setting.RulesetValue(protectRuleset()))
	protectAbsent := settingdef.SendValue(protectUnit, setting.Absent())
	// 作成の基準は存在しないことを、値の変更と削除の基準は計画時に観測した値の存在を予定する (rulesetChangeOf)
	absentRuleset := PreconditionBasis{Unit: protectUnit, AnticipatedValue: AnticipateValue(setting.Absent())}
	observedRuleset := PreconditionBasis{Unit: protectUnit, AnticipatedValue: AnticipateValue(setting.RulesetValue(protectRuleset())), RulesetIdentityBasis: ObservedRulesetIdentityBasis(42)}
	rulesetWithoutID := observedRuleset
	rulesetWithoutID.RulesetIdentityBasis = RulesetIdentityBasis{}
	legacy := mustEnvironmentName(t, "legacy")
	legacyUnit := setting.EnvironmentUnit(legacy)
	legacyDeletion := operation(settingdef.EnvironmentDeletionEndpoint(legacy), settingdef.SendValue(legacyUnit, setting.Absent()))
	loss := &EnvironmentDeletionLoss{Variables: []observation.Variable{}, Secrets: []observation.EnvironmentSecret{}}
	observedLegacy := PreconditionBasis{
		Unit: legacyUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), AnticipatedEnvironmentDeletionLoss: loss,
	}
	legacyWithoutID, legacyWithoutLoss, anotherEnvironment := observedLegacy, observedLegacy, observedLegacy
	legacyWithoutID.EnvironmentIdentityBasis = EnvironmentIdentityBasis{}
	legacyWithoutLoss.AnticipatedEnvironmentDeletionLoss = nil
	anotherEnvironment.Unit = setting.EnvironmentUnit(mustEnvironmentName(t, "staging"))
	cases := []struct {
		name      string
		change    LogicalChange
		operation UpdateOperation
		wantPanic bool
	}{
		{name: "changed setting with the required setting passes", change: changeOfKeys(setting.HasWiki), operation: operation(repository, send(setting.HasWiki), send(setting.HasIssues))},
		{
			name: "implied state of a changed setting passes", change: changeOfKeys(setting.HasProjects),
			operation: operation(repository, send(setting.HasProjects), send(setting.HasWiki), send(setting.HasIssues)),
		},
		{name: "values without the required setting of the contract panic", change: changeOfKeys(setting.HasWiki), operation: operation(repository, send(setting.HasWiki)), wantPanic: true},
		{
			name: "setting neither changed nor required panics", change: changeOfKeys(setting.HasWiki),
			operation: operation(repository, send(setting.HasWiki), send(setting.HasIssues), send(setting.HasProjects)), wantPanic: true,
		},
		{
			name: "changed members of a grouping in one request sent together pass", change: changeOfKeys(setting.AllowSquashMerge, setting.AllowRebaseMerge),
			operation: operation(repository, send(setting.AllowSquashMerge), send(setting.AllowRebaseMerge), send(setting.HasIssues)),
		},
		{
			name: "only changed member of a grouping in one request sent alone passes", change: changeOfKeys(setting.AllowSquashMerge),
			operation: operation(repository, send(setting.AllowSquashMerge), send(setting.HasIssues)),
		},
		{
			name: "member of a grouping in one request sent without a changed setting outside the grouping passes", change: changeOfKeys(setting.AllowSquashMerge, setting.HasWiki),
			operation: operation(repository, send(setting.AllowSquashMerge), send(setting.HasIssues)),
		},
		{
			name: "member of a grouping in sequential requests sent without the other changed member passes", change: changeOfKeys(setting.AllowAutoMerge, setting.WebCommitSignoffRequired),
			operation: operation(repository, send(setting.AllowAutoMerge), send(setting.HasIssues)),
		},
		{
			name: "member of a grouping in one request sent without the other changed member panics", change: changeOfKeys(setting.AllowSquashMerge, setting.AllowRebaseMerge),
			operation: operation(repository, send(setting.AllowSquashMerge), send(setting.HasIssues)), wantPanic: true,
		},
		{
			name: "ruleset creation anticipating absence without an observed ID passes", change: changeOf(protectUnit),
			operation: withBases(operation(settingdef.RulesetCreationEndpoint(protect), protectValue), absentRuleset),
		},
		{
			// 予定を読むのは宛先の Ruleset の基準だけで、別の設定の基準が値を予定しても ID を求めない
			name: "ruleset creation with a basis of another setting anticipating a value passes", change: changeOf(protectUnit),
			operation: withBases(operation(settingdef.RulesetCreationEndpoint(protect), protectValue), absentRuleset, PreconditionBasis{
				Unit: setting.RepositorySettingUnit(setting.HasWiki), AnticipatedValue: AnticipateValue(setting.BoolValue(true)),
			}),
		},
		{name: "ruleset value update based on an observed ID passes", change: changeOf(protectUnit), operation: withBases(operation(settingdef.RulesetValueUpdateEndpoint(protect), protectValue), observedRuleset)},
		{name: "ruleset deletion based on an observed ID passes", change: changeOf(protectUnit), operation: withBases(operation(settingdef.RulesetDeletionEndpoint(protect), protectAbsent), observedRuleset)},
		// 値の変更と削除は宛先を計画時に観測した ID で決めるため、ID の基準がなければ承認のあと先行する変更を送ってから止まる
		{
			name: "ruleset value update anticipating existence without an observed ID panics", change: changeOf(protectUnit),
			operation: withBases(operation(settingdef.RulesetValueUpdateEndpoint(protect), protectValue), rulesetWithoutID), wantPanic: true,
		},
		{
			name: "ruleset deletion anticipating existence without an observed ID panics", change: changeOf(protectUnit),
			operation: withBases(operation(settingdef.RulesetDeletionEndpoint(protect), protectAbsent), rulesetWithoutID), wantPanic: true,
		},
		{name: "environment deletion based on an observed ID and what it loses passes", change: changeOf(legacyUnit), operation: withBases(legacyDeletion, observedLegacy)},
		// 承認のあとに作り直された Environment か、示していない値を持つ Environment を消さないため、どちらの基準も欠かせない
		{name: "environment deletion without an observed ID panics", change: changeOf(legacyUnit), operation: withBases(legacyDeletion, legacyWithoutID), wantPanic: true},
		{name: "environment deletion without what it loses panics", change: changeOf(legacyUnit), operation: withBases(legacyDeletion, legacyWithoutLoss), wantPanic: true},
		{name: "environment deletion whose basis is of another environment panics", change: changeOf(legacyUnit), operation: withBases(legacyDeletion, anotherEnvironment), wantPanic: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if panicked := recover() != nil; panicked != tc.wantPanic {
					t.Errorf("checkUpdateOperation() panicked = %t, want %t", panicked, tc.wantPanic)
				}
			}()
			checkUpdateOperation(tc.change, tc.operation, definitions)
		})
	}
}
