package execution

import (
	"net/http"
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// PossibleCauses は、記録に添える原因の候補の種類を返す。候補がなければ nil を返す。
// 候補を添えるのは、更新操作がすべて成功したあと期待状態と一致しなかった記録 (候補は高々一つ) と、更新操作が拒否された記録 (候補は複数あり得る) である。
// 成否不明の更新操作がある記録には添えない。
func (r ChangeRecord) PossibleCauses() []settingdef.PossibleCauseKind {
	if r.updatesSucceeded() {
		if kind, ok := r.mismatchCause(); ok {
			return []settingdef.PossibleCauseKind{kind}
		}
		return nil
	}
	for i, operation := range r.operations {
		if operation.update == github.UpdateRejected {
			return rejectionCauses(r.change.Operations[:i+1], operation.rejectionStatus, settingdef.All())
		}
	}
	return nil
}

// mismatchCause は、更新操作がすべて成功したあと期待状態と一致しなかった記録について、原因の候補の種類と真を返す。候補がなければ偽を返す。
// 一致しなかった管理設定を期待状態の並びで見て、最初に候補を持つものの候補を返す。
// 更新エンドポイントの契約が受け付けたあとも処理を続けるとする設定は、処理が終わっていないことを候補にする。
func (r ChangeRecord) mismatchCause() (settingdef.PossibleCauseKind, bool) {
	// 一致しなかった管理設定は不一致の確認結果だけが持つため、確認結果の区別は改めて見ない
	definitions := settingdef.All()
	for _, managed := range r.change.ManagedSettings {
		i := slices.IndexFunc(r.confirmation.mismatched, func(m MismatchedSetting) bool { return managed.Unit.Same(m.Unit) })
		if i < 0 {
			continue
		}
		for _, cause := range definitions.MismatchCausesOf(managed.Unit.Key()) {
			if cause.Applies(r.confirmation.mismatched[i].Observed, managed.Desired) {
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

// rejectionCauses は、論理的な設定変更の更新操作 operations の最後の一つがステータス status で拒否されたときの原因の候補の種類を、重ねずに返す。なければ nil を返す。
// operations の最後より前は、拒否の前に成功した更新操作である (先行する更新操作が成功したときだけ後続を送るため)。
// 更新の前提は、前提の設定を拒否された更新要求でも、先に成功した更新要求でも送っていないときに限る。
// 送っていれば、reco が前提を満たしたあとの拒否で、前提の設定が承認のあとに変わったことでは説明できないため。
func rejectionCauses(operations []changeplan.UpdateOperation, status int, d settingdef.Definitions) []settingdef.PossibleCauseKind {
	rejected := operations[len(operations)-1]
	var kinds []settingdef.PossibleCauseKind
	add := func(kind settingdef.PossibleCauseKind) {
		if !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	for _, cause := range d.RejectionCausesAt(rejected.Endpoint) {
		if cause.Applies(status, rejected.SentValues) {
			add(cause.Kind())
		}
	}
	for _, sent := range rejected.SentValues {
		value, ok := sent.Value()
		if !ok {
			continue
		}
		for _, p := range d.PrerequisitesOf(sent.Unit().Key()) {
			if p.RejectsWith(status) && p.AppliesTo(value) && !slices.ContainsFunc(operations, sendsSetting(p.Prerequisite())) {
				add(settingdef.CausePrerequisiteNotSatisfied)
			}
		}
	}
	if status == http.StatusNotFound && d.ContractOf(rejected.Endpoint).RejectsMissingDestination {
		add(settingdef.CauseDestinationRemoved)
	}
	return kinds
}

// sendsSetting は、更新操作が key の形の設定を送るかを返す関数を返す。
// 更新の前提の前提の設定は、依存する設定と同じリポジトリリソースの設定として形で定まるため (計画が前提を引くときと同じく)、形だけで比べる。
func sendsSetting(key setting.Key) func(changeplan.UpdateOperation) bool {
	return func(operation changeplan.UpdateOperation) bool {
		return slices.ContainsFunc(operation.SentValues, func(v settingdef.SentValue) bool { return v.Unit().Key() == key })
	}
}
