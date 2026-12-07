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

// resultOf は、範囲 scope の観測結果で、General と範囲の領域のリポジトリ設定をすべて持ち、set で渡したものを加えたものを返す。
func resultOf(scope Scope, set func(b *ResultBuilder)) Result {
	b := NewResultBuilder(1, scope)
	setSettingsOf(b, append(slices.Clone(scope.areas), setting.AreaGeneral)...)
	set(b)
	return b.Build()
}
