package observation

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
)

// setSettingsOf は、b に、設定の領域 areas のリポジトリ設定をすべて渡す。
// 設定の値を読まないテストのための観測結果で、設定ごとの値の種別によらず渡せるよう、値の返らなかった観測不能にする。
func setSettingsOf(b *ResultBuilder, areas ...setting.Area) {
	for _, key := range setting.RepositorySettingUnits() {
		if slices.Contains(areas, key.Area()) {
			b.SetSetting(key, Unavailable[setting.Value](UnverifiableNotReturned))
		}
	}
}

// builderWith は、given の設定の領域と General を範囲とし、given の設定を given の観測結果に、範囲のほかのリポジトリ設定を値の返らなかった観測不能にした ResultBuilder を返す。
// 上限を求める設定の領域は、given に含めない。
func builderWith(given map[setting.Key]SettingObservation[setting.Value]) *ResultBuilder {
	areas := []setting.Area{setting.AreaGeneral}
	for key := range given {
		areas = append(areas, key.Area())
	}
	b := NewResultBuilder(1, ScopeOf(nil).WithAreas(areas...))
	for _, key := range setting.RepositorySettingUnits() {
		if o, ok := given[key]; ok {
			b.SetSetting(key, o)
		} else if slices.Contains(areas, key.Area()) {
			b.SetSetting(key, Unavailable[setting.Value](UnverifiableNotReturned))
		}
	}
	return b
}

// actionsPermissions は、Actions の実行許可の4設定を、有効状態、許可ポリシー、選択方式の許可条件、sha_pinning_required の観測結果にしたものを返す。
func actionsPermissions(enabled, allowed, selected, shaPinningRequired SettingObservation[setting.Value]) map[setting.Key]SettingObservation[setting.Value] {
	return map[setting.Key]SettingObservation[setting.Value]{
		setting.ActionsEnabled:     enabled,
		setting.AllowedActions:     allowed,
		setting.SelectedActions:    selected,
		setting.SHAPinningRequired: shaPinningRequired,
	}
}

// defaultSetup は、CodeQL Default setup の4設定を、状態、解析する言語、Query suite、Threat model の観測結果にしたものを返す。
func defaultSetup(state, languages, querySuite, threatModel SettingObservation[setting.Value]) map[setting.Key]SettingObservation[setting.Value] {
	return map[setting.Key]SettingObservation[setting.Value]{
		setting.DefaultSetupState:       state,
		setting.DefaultSetupLanguages:   languages,
		setting.DefaultSetupQuerySuite:  querySuite,
		setting.DefaultSetupThreatModel: threatModel,
	}
}

// resultOf は、範囲 scope の観測結果で、General と範囲の領域のリポジトリ設定をすべて持ち、set で渡したものを加えたものを返す。
func resultOf(scope Scope, set func(b *ResultBuilder)) Result {
	b := NewResultBuilder(1, scope)
	setSettingsOf(b, append(slices.Clone(scope.areas), setting.AreaGeneral)...)
	set(b)
	return b.Build()
}
