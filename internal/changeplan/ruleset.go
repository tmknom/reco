package changeplan

import (
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// rulesetChangeOf は、Ruleset の変更予定 s を、更新操作一つの論理的な設定変更にする。
// 期待値が存在しないことなら、計画時の観測が値のときだけ削除で、存在しないことを送る。
// 期待値が値なら、計画時の観測が存在しないことなら作成、値なら値の変更で、宣言の値を送る。
// いずれも計画時の観測を変更前提の基準にし、値の変更と削除は、計画時に観測した ID も基準にする。作成の ID の基準はゼロ値である。
// 不一致でない計画と、観測も期待値も存在しない計画は、更新エンドポイントを決められないため止まる。
// 値の変更と削除の ID の基準がないことは、承認の前の検査 (checkRulesetIdentityBasis) が止める。
func rulesetChangeOf(s SettingPlan) LogicalChange {
	if s.Judgment.Result() != Mismatch {
		return invariant.Violated[LogicalChange]("changeplan: %s is not a mismatch to change", s.Unit.String())
	}
	endpoint, value := settingdef.RulesetValueUpdateEndpoint(s.Unit.Ruleset()), s.Desired
	switch {
	case s.IsDeletion():
		if observed, _ := s.Observed.Value(); observed.Equal(setting.Absent()) {
			return invariant.Violated[LogicalChange]("changeplan: %s is absent and declared absent, nothing to change", s.Unit.String())
		}
		endpoint, value = settingdef.RulesetDeletionEndpoint(s.Unit.Ruleset()), setting.Absent()
	case s.IsConfirmedCreation():
		endpoint = settingdef.RulesetCreationEndpoint(s.Unit.Ruleset())
	}
	return LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}},
		Operations: []UpdateOperation{{
			Endpoint: endpoint, SentValues: []settingdef.SentValue{settingdef.SendValue(s.Unit, value)},
			PreconditionBases: []PreconditionBasis{{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed), RulesetIdentityBasis: s.RulesetIdentityBasis}},
		}},
	}
}

// AnticipatedRulesetID は、Ruleset の値の変更と削除の宛先の、承認時に予定した ID と真を返す。
// 宛先は更新直前の観測から引かず、計画時に観測した ID に固定する (INV-004)。
// 更新操作の管理の単位の変更前提に観測した ID の基準がなければ偽を返す。作成と、Ruleset 以外の更新操作が当たる。
func (o UpdateOperation) AnticipatedRulesetID() (observation.RulesetID, bool) {
	for _, basis := range o.PreconditionBases {
		if !basis.Unit.Same(o.Unit()) {
			continue
		}
		if id, ok := basis.RulesetIdentityBasis.ID(); ok {
			return id, true
		}
	}
	return 0, false
}
