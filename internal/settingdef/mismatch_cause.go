package settingdef

import "github.com/tmknom/reco/internal/setting"

// MismatchCause は不一致の候補の事実で、更新操作がすべて成功したあと期待状態と一致しなかった管理設定のうち、期待値が desired のものに、
// 種類の原因の候補を添えること。候補は GitHub の応答が示さない原因の推測で、対象のリポジトリが候補の条件に当たるかは確かめない (アーキテクチャ設計の更新操作の結果と期待状態の確認)。
// フィールドを公開しないのは、条件の期待値を持たない事実を作らせないため。
type MismatchCause struct {
	setting setting.Key
	kind    PossibleCauseKind
	desired setting.Value
}

// MismatchedBecause は、key の期待値が desired のときに、種類 kind の原因の候補を添える事実を返す。
func MismatchedBecause(key setting.Key, kind PossibleCauseKind, desired setting.Value) MismatchCause {
	return MismatchCause{setting: key, kind: kind, desired: desired}
}

// Setting は、候補を添える設定を返す。
func (c MismatchCause) Setting() setting.Key {
	return c.setting
}

// Kind は、原因の候補の種類を返す。
func (c MismatchCause) Kind() PossibleCauseKind {
	return c.kind
}

// Applies は、期待値 desired の管理設定に、この候補を添えるかを返す。
func (c MismatchCause) Applies(desired setting.Value) bool {
	return desired.Equal(c.desired)
}
