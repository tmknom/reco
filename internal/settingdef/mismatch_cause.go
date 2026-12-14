package settingdef

import "github.com/tmknom/reco/internal/setting"

// MismatchCause は不一致の候補の事実で、更新操作がすべて成功したあと期待状態と一致しなかった管理設定のうち、更新後の観測値と期待値が条件を満たすものに、
// 種類の原因の候補を添えること。候補は GitHub の応答が示さない原因の推測で、対象のリポジトリが候補の条件に当たるかは確かめない (アーキテクチャ設計の更新操作の結果と期待状態の確認)。
// フィールドを公開しないのは、条件を持たない事実を作らせないため。
type MismatchCause struct {
	setting setting.Key
	kind    PossibleCauseKind
	applies func(observed, desired setting.Value) bool
}

// MismatchedBecause は、key の期待値が desired のときに、種類 kind の原因の候補を添える事実を返す。
func MismatchedBecause(key setting.Key, kind PossibleCauseKind, desired setting.Value) MismatchCause {
	return MismatchedBecauseWhen(key, kind, func(_, d setting.Value) bool { return d.Equal(desired) })
}

// MismatchedBecauseWhen は、key の不一致のうち、更新後の観測値と期待値が applies を満たすものに、種類 kind の原因の候補を添える事実を返す。
// 期待値だけでは決まらず、観測値が期待値からどう外れたかで原因を限るときに使う。
func MismatchedBecauseWhen(key setting.Key, kind PossibleCauseKind, applies func(observed, desired setting.Value) bool) MismatchCause {
	return MismatchCause{setting: key, kind: kind, applies: applies}
}

// Setting は、候補を添える設定を返す。
func (c MismatchCause) Setting() setting.Key {
	return c.setting
}

// Kind は、原因の候補の種類を返す。
func (c MismatchCause) Kind() PossibleCauseKind {
	return c.kind
}

// Applies は、更新後の観測値 observed と期待値 desired の組の不一致に、この候補を添えるかを返す。
func (c MismatchCause) Applies(observed, desired setting.Value) bool {
	return c.applies(observed, desired)
}
