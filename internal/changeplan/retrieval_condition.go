package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// impliesRetrievalCondition は、key の期待値が含む状態が、取得条件 c の上位の設定を求める状態にするかを返す。
func impliesRetrievalCondition(key setting.Key, c settingdef.RetrievalUnderUpperState, definitions settingdef.Definitions) bool {
	return slices.ContainsFunc(definitions.ImpliedStatesOf(key), func(implied settingdef.ImpliedState) bool {
		return implied.Implied == c.Upper() && c.Required().SatisfiedBy(implied.Value)
	})
}
