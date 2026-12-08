package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// mergeMethodsLeftDisabled は、照合した管理設定 s がマージ方式の確認済みの差分で、同じリポジトリの照合した管理設定 settings (s を含む) と
// 計画時の観測結果 observed から求めた更新後のマージ方式の値がすべて無効になるとき、無効のまま残るマージ方式を YAML 設定仕様の表の並びで返す (General の設計の適用可能性と副作用)。
// 当たらなければ nil を返す。有効にする差分は、s 自身の期待値が有効のため当たらない。
func mergeMethodsLeftDisabled(s reconciledSetting, settings []reconciledSetting, observed observation.Result) []setting.Key {
	if !slices.Contains(setting.MergeMethods(), s.Unit.Key()) || s.Result != Mismatch {
		return nil
	}
	var leftDisabled []setting.Key
	for _, key := range setting.MergeMethods() {
		unit := setting.RepositorySettingUnit(key)
		if i := slices.IndexFunc(settings, func(p reconciledSetting) bool { return p.Unit.Same(unit) }); i >= 0 {
			if settings[i].Desired.Bool() {
				return nil
			}
			continue
		}
		if v, ok := observed.Setting(unit).Value(); ok && v.Bool() {
			return nil
		}
		leftDisabled = append(leftDisabled, key)
	}
	if len(leftDisabled) == 0 {
		return invariant.Violated[[]setting.Key]("changeplan: every merge method is declared false with %s", s.Unit.Key())
	}
	return leftDisabled
}

// mergeMethodsChange は、同じリポジトリの管理設定の計画 settings のうちマージ方式の変更予定を、計画の並びで、一つの更新要求で送る一つの論理的な設定変更にまとめる
// (General の設計の論理的な設定変更と更新操作)。
// 基準は、まとめた各マージ方式の計画時の観測値だけで、宣言していないマージ方式と一致したマージ方式は含めない。
// マージ方式の変更予定がなければ送るものがないため止まる。
func mergeMethodsChange(settings []SettingPlan) LogicalChange {
	var desired []configuration.ManagedSetting
	var bases []PreconditionBasis
	for _, s := range settings {
		if !slices.Contains(setting.MergeMethods(), s.Unit.Key()) || !s.IsPlannedChange() {
			continue
		}
		desired = append(desired, configuration.ManagedSetting{Unit: s.Unit, Desired: s.Desired})
		bases = append(bases, PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)})
	}
	if len(desired) == 0 {
		return invariant.Violated[LogicalChange]("changeplan: no merge method change to bundle")
	}
	return LogicalChange{
		ManagedSettings: desired,
		Operations:      []UpdateOperation{{Kind: MergeMethodsUpdate, Unit: desired[0].Unit, Settings: desired, PreconditionBases: bases}},
	}
}
