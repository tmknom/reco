package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// checkBeforeApproval は、change を承認の前に、承認のあと先行する変更を送ってから止まらずに実行できる形かを確かめ、できなければ止まる。
// 期待状態のない論理的な設定変更は更新後に何も確かめずに完了になり、変更前提の基準のない更新操作は何も確かめずに送られるため、
// apply はどちらも書き込みのあとで止まる。
func checkBeforeApproval(change LogicalChange, definitions settingdef.Definitions) {
	if len(change.ManagedSettings) == 0 {
		invariant.Violated[struct{}]("changeplan: logical change has no desired state to confirm")
	}
	for _, operation := range change.Operations {
		checkUpdateOperation(change, operation, definitions)
		if len(operation.PreconditionBases) == 0 {
			invariant.Violated[struct{}]("changeplan: %s has no precondition basis to check before the update", operation.Unit().String())
		}
	}
}

// checkUpdateOperation は、論理的な設定変更 change の更新操作 operation が、承認のあと先行する変更を送ってから止まらずに送れる形かを確かめ、送れなければ止まる。
// 送る値が更新エンドポイントの契約に合うかは、GitHub 連携が要求を送る前に確かめる判定と同じ settingdef.Definitions.CheckSentValues で確かめる。
// そのうえで changeplan の規則として、change が変える設定か必須の項目だけを送ること (別の論理的な設定変更の値や承認していない値を送らないため) と、
// まとめ方、宛先の ID、削除で失われるものの規則を確かめる。
func checkUpdateOperation(change LogicalChange, operation UpdateOperation, d settingdef.Definitions) {
	d.CheckSentValues(operation.Endpoint, operation.SentValues)
	required := d.ContractOf(operation.Endpoint).Required
	changing := settingsToChange(change.Units(), d)
	for _, v := range operation.SentValues {
		if !slices.ContainsFunc(changing, v.Unit().Same) && !slices.Contains(required, v.Unit().Key()) {
			invariant.Violated[struct{}]("changeplan: update operation of %s sends %s that is neither changed nor required", operation.Unit().String(), v.Unit().String())
		}
	}
	checkGroupedInOneRequest(change, operation, d)
	checkRulesetIdentityBasis(operation)
	checkEnvironmentDeletionBasis(operation)
}

// checkGroupedInOneRequest は、一つの要求で送るまとめ方のメンバーを送る更新操作 operation が、change が変えるそのまとめ方のメンバーをすべて送るかを確かめ、送らなければ止まる。
// メンバーを別々の要求で送ると、まとめた理由 (GitHub が拒否する組み合わせや、処理中の構成への要求) に当たるため。
func checkGroupedInOneRequest(change LogicalChange, operation UpdateOperation, d settingdef.Definitions) {
	for _, v := range operation.SentValues {
		g, ok := d.GroupingOf(v.Unit().Key())
		if !ok || g.Requests != settingdef.GroupedInOneRequest {
			continue
		}
		for _, unit := range change.Units() {
			if slices.Contains(g.Members, unit.Key()) && !sendsTo(operation.SentValues, unit) {
				invariant.Violated[struct{}]("changeplan: %s is grouped in one request but updated without %s", v.Unit().String(), unit.String())
			}
		}
	}
}

// checkRulesetIdentityBasis は、Ruleset そのものの更新操作 operation が、承認時に Ruleset が存在すると予定するなら (値の変更と削除)、
// 宛先を決める計画時に観測した ID の基準を持つかを確かめ、持たなければ止まる。存在を予定した Ruleset への要求は、承認時に観測した ID の Ruleset へ送るため。
// どの更新操作が当たるかを更新エンドポイントの種類ではなく基準の予定で決めるのは、種類から要求の形への対応を GitHub 連携だけが持つため。
func checkRulesetIdentityBasis(operation UpdateOperation) {
	resource, ok := operation.Endpoint.Resource()
	if !ok || resource.Key() != setting.RulesetResource || !anticipatesExistence(resource, operation.PreconditionBases) {
		return
	}
	if _, ok := operation.AnticipatedRulesetID(); !ok {
		invariant.Violated[struct{}]("changeplan: %s has no observed ID to send the update to", operation.Unit().String())
	}
}

// anticipatesExistence は、変更前提の基準 bases のうち、リポジトリリソース resource の基準が、その存在を予定するかを返す。
func anticipatesExistence(resource setting.Unit, bases []PreconditionBasis) bool {
	return slices.ContainsFunc(bases, func(basis PreconditionBasis) bool {
		v, ok := basis.AnticipatedValue.Value()
		return ok && basis.Unit.Same(resource) && !v.Equal(setting.Absent())
	})
}

// checkEnvironmentDeletionBasis は、Environment の削除の更新操作 operation が、自分の管理の単位の基準に、計画時に観測した ID と削除で失われるものを持つかを確かめ、持たなければ止まる。
// 承認のあとに作り直された Environment か、承認の前に示していない値を持つ Environment を消さないため。
func checkEnvironmentDeletionBasis(operation UpdateOperation) {
	if !operation.DeletesEnvironment() {
		return
	}
	for _, basis := range operation.PreconditionBases {
		if _, ok := basis.EnvironmentIdentityBasis.ID(); ok && basis.Unit.Same(operation.Unit()) && basis.AnticipatedEnvironmentDeletionLoss != nil {
			return
		}
	}
	invariant.Violated[struct{}]("changeplan: deletion of %s has no observed ID and loss to check before it is sent", operation.Unit().String())
}
