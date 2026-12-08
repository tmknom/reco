package settingdef

import "github.com/tmknom/reco/internal/setting"

// Dependency は設定の依存関係で、前提の設定を無効にすると GitHub が依存する設定も無効にする、前提の設定と依存する設定の組。
type Dependency struct {
	Prerequisite, Dependent setting.Key
	// DisabledDependent は依存する設定の無効の値。
	DisabledDependent setting.Value
	// DisabledKind は、前提の設定を無効にする変更が依存する設定を無効にすることを、変更に伴う副作用として示すときの種類。
	DisabledKind SideEffectKind
}

// Required は、依存する設定を保つために前提の設定に求める状態を返す。
// 依存関係は前提の設定を無効にすると依存する設定も無効にする関係のため、どの依存関係も前提の設定が有効であることを求める。
func (d Dependency) Required() RequiredState {
	return RequiresValue(setting.BoolValue(true))
}

// sideEffect は、依存関係を値を変える形の副作用として返す。依存関係は、起こす設定を戻すと戻る副作用に当たらない。
func (d Dependency) sideEffect() ValueSideEffect {
	return ValueChangedOutside(d.DisabledKind, d.Prerequisite, d.Required(), d.Dependent, d.DisabledDependent)
}
