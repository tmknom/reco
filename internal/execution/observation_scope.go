package execution

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// scopeBeforeUpdate は、change の更新直前の観測の範囲を返す。
// 比べる管理の単位から範囲を作る。変更前提と更新要求の宛先は、どれもこの単位の設定とリポジトリリソースしか引かないため、ほかを読まなくても判断は変わらない。
// 比べる変更対象外の設定を読むため、更新操作の更新エンドポイントで観測する設定の領域を加える。
// Environment の削除の宛先は、変更前提で削除で失われるものを比べるため、変数と Secret の一覧まで読む。
// 変更前提が存在を予定するブランチは、その存在を読む。
func scopeBeforeUpdate(change changeplan.LogicalChange) observation.Scope {
	return observation.ScopeOf(comparedUnits(change)).
		WithAreas(endpointAreas(change)...).
		WithEnvironmentDeletionLosses(environmentDeletionDestinations(change)...).
		WithBranch(anticipatedExistingBranch(change))
}

// anticipatedExistingBranch は、change の更新操作の変更前提が存在を予定するブランチの名前を、実行順で最初のものから返す。予定しなければ空文字列を返す。
// 一つの論理的な設定変更が予定するのは、デフォルトブランチの一つの宣言から決まる一つのブランチである。
func anticipatedExistingBranch(change changeplan.LogicalChange) string {
	for _, operation := range change.Operations {
		if name := anticipatedExistingBranchOfOperation(operation); name != "" {
			return name
		}
	}
	return ""
}

// anticipatedExistingBranchOfOperation は、operation の変更前提が存在を予定するブランチの名前を返す。予定しなければ空文字列を返す。
func anticipatedExistingBranchOfOperation(operation changeplan.UpdateOperation) string {
	for _, basis := range operation.PreconditionBases {
		if branch, ok := anticipatedExistingBranchOf(basis); ok {
			return branch
		}
	}
	return ""
}

// scopeAfterUpdate は、change の更新後の観測の範囲を返す。
// 期待状態の確認と変更対象外の設定の比較は、更新直前と同じく、比べる管理の単位と更新エンドポイントで観測する設定しか引かない。
// ただし Environment の削除の宛先は、期待状態を一覧での存在だけで確かめ、変更対象外の設定として比べるものもないため、リポジトリリソースごとの読み取りの範囲から外す。
// 一覧の反映が遅れて残った Environment の中を読むと、一覧にあった Environment への 404 が観測の失敗になり、観測し直しに進まないため。
// 一覧で存在を確かめるため、設定の領域は外さない。
func scopeAfterUpdate(change changeplan.LogicalChange) observation.Scope {
	return observation.ScopeOf(comparedUnits(change)).
		WithAreas(endpointAreas(change)...).
		WithoutResourceReadsOf(environmentDeletionDestinations(change)...)
}

// endpointAreas は、change の更新操作の更新エンドポイントで観測する設定の領域を返す。
// 一つの更新エンドポイントが複数の設定の領域の設定を受け付けることがある (General と Secret scanning)。
func endpointAreas(change changeplan.LogicalChange) []setting.Area {
	definitions := settingdef.All()
	var areas []setting.Area
	for _, operation := range change.Operations {
		for _, observed := range definitions.ObservedSettingsAt(operation.Endpoint) {
			areas = append(areas, observed.Unit().Key().Area())
		}
	}
	return areas
}

// environmentDeletionDestinations は、change の Environment の削除の宛先の宣言の名前を返す。
func environmentDeletionDestinations(change changeplan.LogicalChange) []setting.EnvironmentName {
	var names []setting.EnvironmentName
	for _, operation := range change.Operations {
		if operation.DeletesEnvironment() {
			names = append(names, operation.Unit().Environment())
		}
	}
	return names
}

// comparedUnits は、change の更新直前と更新後の観測で比べる管理の単位を、重複を除かずに返す。
// 更新直前と更新後の観測の範囲が同じ単位から作られ、片方だけに単位を足して範囲が食い違わないようにするため。
func comparedUnits(change changeplan.LogicalChange) []setting.Unit {
	var units []setting.Unit
	for _, operation := range change.Operations {
		units = append(units, operation.Unit())
		for _, basis := range operation.PreconditionBases {
			units = append(units, basis.Unit)
		}
	}
	return append(units, change.Units()...)
}
