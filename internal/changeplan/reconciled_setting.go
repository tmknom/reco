package changeplan

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// reconciledSetting は、照合を終え、適用可能性を判断する前の一つの管理設定。
// 判断の前の段階は計画の生成の途中にだけあり、変更計画 (Plan) には SettingPlan だけが入る。
// フィールドの意味は SettingPlan の同名のフィールドと同じである。
type reconciledSetting struct {
	Unit                     setting.Unit
	Observed                 observation.SettingObservation[setting.Value]
	EnvironmentIdentityBasis EnvironmentIdentityBasis
	RulesetIdentityBasis     RulesetIdentityBasis
	Desired                  setting.Value
	Result                   ReconciliationResult
	// UninterpretedParts は、値が解釈しない部分を含むことを理由に比較不能な Ruleset と、削除で失われる値を解釈しない部分のために示せない Environment の削除の宣言でだけ、
	// その解釈しなかったものを観測の並びで持つ。ほかの管理設定では nil。適用不能の判断が、理由に伴う内訳として読む。
	UninterpretedParts []observation.UninterpretedPart
	// DeletedValueUnavailableReason は、存在を観測した Environment の削除の宣言で、削除で失われる値の全体を示せないときだけ、その理由を持つ。
	// ほかの管理設定と、示せる削除ではゼロ値。適用不能の判断が、削除の適用不能の理由を決めるのに読む。
	DeletedValueUnavailableReason observation.UnavailableReason
	EnvironmentDeletionLoss       *EnvironmentDeletionLoss
}

// newReconciledSetting は、観測値があるときは、期待値が宣言した項目に限った値で Observed を組み立て直す。
// 省略した項目を、表示の現在値にも、Observed から作る変更前提の基準にも持ち込まないため。
func newReconciledSetting(unit setting.Unit, observed observation.SettingObservation[setting.Value], desired setting.Value) reconciledSetting {
	result := ReconcileSetting(desired, observed)
	if v, ok := observed.Value(); ok {
		observed = observation.Observed(v.WithItemsDeclaredIn(desired))
	}
	return reconciledSetting{Unit: unit, Observed: observed, Desired: desired, Result: result}
}

// reconciledSettingOf は、照合した管理設定 settings から、管理の単位 unit のものを返す。管理範囲になければ偽を返す。
func reconciledSettingOf(settings []reconciledSetting, unit setting.Unit) (reconciledSetting, bool) {
	for _, s := range settings {
		if s.Unit.Same(unit) {
			return s, true
		}
	}
	return reconciledSetting{}, false
}

// declaresUnit は、照合した管理設定 settings に管理の単位 unit のものがあるかを返す。
func declaresUnit(settings []reconciledSetting, unit setting.Unit) bool {
	_, ok := reconciledSettingOf(settings, unit)
	return ok
}
