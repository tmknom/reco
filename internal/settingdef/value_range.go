package settingdef

import "github.com/tmknom/reco/internal/setting"

// ValueRange は設定できる値の範囲で、GitHub が上限を超える値の更新を拒否して値を変えないこと。上限は計画時の観測が読む。
// 範囲は上限だけで、下限は入力検証が拒否する。
type ValueRange struct {
	Setting setting.Key
	// Magnitude は、期待値から上限と比べる数を読む。
	Magnitude func(setting.Value) int
}
