package execution

import (
	"slices"

	"github.com/tmknom/reco/internal/settingdef"
)

// PossibleCause は、更新操作がすべて成功したあと期待状態と一致しなかった記録について、原因の候補の種類と真を返す。候補がなければ偽を返す。
// 一致しなかった管理設定を期待状態の並びで見て、最初に候補を持つものの候補を返す。
// 設定の定義の原因の候補の事実のほか、更新エンドポイントの契約が受け付けたあとも処理を続けるとする設定は、処理が終わっていないことを候補にする。
func (r ChangeRecord) PossibleCause() (settingdef.PossibleCauseKind, bool) {
	// 一致しなかった管理設定は不一致の確認結果だけが持つため、確認結果の区別は改めて見ない
	if !r.updatesSucceeded() {
		return 0, false
	}
	definitions := settingdef.All()
	for _, managed := range r.change.ManagedSettings {
		if !slices.ContainsFunc(r.confirmation.mismatched, managed.Unit.Same) {
			continue
		}
		for _, cause := range definitions.PossibleCausesOf(managed.Unit.Key()) {
			if cause.Applies(managed.Desired) {
				return cause.Kind(), true
			}
		}
		for _, operation := range r.change.Operations {
			if slices.Contains(definitions.ContractOf(operation.Endpoint).ProcessedAfterAcceptance, managed.Unit.Key()) {
				return settingdef.CauseProcessingNotFinished, true
			}
		}
	}
	return 0, false
}
