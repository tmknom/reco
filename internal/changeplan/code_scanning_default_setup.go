package changeplan

import (
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// defaultSetupChange は、同じリポジトリの管理設定の計画 settings のうち CodeQL Default setup の変更予定を、計画の並びで、一つの更新要求で送る一つの論理的な設定変更にまとめる
// (Security の設計の論理的な設定変更と更新操作)。
// 基準は、まとめた各設定の計画時の観測結果と、未構成にする変更の副作用の設定で、宣言していない設定と一致した設定は含めない。
// Default setup の変更予定がなければ送るものがないため止まる。
func defaultSetupChange(settings []SettingPlan) LogicalChange {
	var desired []configuration.ManagedSetting
	var bases []PreconditionBasis
	var sideEffects []setting.Unit
	for _, s := range settings {
		if s.Unit.Key().Area() != setting.AreaCodeScanningDefaultSetup || !s.IsPlannedChange() {
			continue
		}
		desired = append(desired, configuration.ManagedSetting{Unit: s.Unit, Desired: s.Desired})
		bases = append(bases, PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)})
		bases = append(bases, sideEffectBases(s)...)
		sideEffects = append(sideEffects, sideEffectSettingsOf(s)...)
	}
	if len(desired) == 0 {
		return invariant.Violated[LogicalChange]("changeplan: no default setup change to bundle")
	}
	return LogicalChange{
		DesiredState:       desired,
		Operations:         []UpdateOperation{{Kind: DefaultSetupUpdate, Unit: desired[0].Unit, Settings: desired, PreconditionBases: bases}},
		SideEffectSettings: sideEffects,
	}
}

// observesDefaultSetup は、Default setup の状態の観測結果 state から、reco がそのリポジトリの Default setup を観測するか (公開リポジトリか) を返す。
// 非公開リポジトリでは読み取り要求を送らずに観測不能とするため (Security の設計の観測)、知らない値と返らなかった値の観測不能は観測するリポジトリ (公開) に数える。
func observesDefaultSetup(state observation.SettingObservation[setting.Value]) bool {
	if _, ok := state.Value(); ok {
		return true
	}
	return state.UnavailableReason() != observation.RepositoryVisibility(observation.VisibilityPrivate)
}
