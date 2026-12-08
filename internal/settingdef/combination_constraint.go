package settingdef

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
)

// CombinationConstraint は組み合わせの制約で、GitHub がメンバーの少なくとも一つが有効でない組み合わせを受け付けず、拒否して値を変えないこと。
// 制約の形は「少なくとも一つが有効」だけで、ほかの形を持つ事実がないため形を属性に持たない。
type CombinationConstraint struct {
	// Members は、組み合わせに関わる設定を YAML 設定仕様の表の並びで持つ。
	Members []setting.Key
}

// has は、key が組み合わせに関わる設定かを返す。
func (c CombinationConstraint) has(key setting.Key) bool {
	return slices.Contains(c.Members, key)
}
