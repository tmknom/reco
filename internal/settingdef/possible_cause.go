package settingdef

import "github.com/tmknom/reco/internal/setting"

// PossibleCause は原因の候補の事実で、更新操作がすべて成功したあと期待状態と一致しなかった管理設定のうち、期待値が desired のものに、
// 種類の原因の候補を添えること。候補は GitHub の応答が示さない原因の推測で、対象のリポジトリが候補の条件に当たるかは確かめない (アーキテクチャ設計の更新操作の結果と期待状態の確認)。
// フィールドを公開しないのは、条件の期待値を持たない事実を作らせないため。
type PossibleCause struct {
	setting setting.Key
	kind    PossibleCauseKind
	desired setting.Value
}

// PossibleCauseKind は、原因の候補の種類。GitHub の事実に基づく原因を表し、文言は表示が決める。
type PossibleCauseKind int

// ゼロ値を定義済みの種類と取り違えないよう 1 から始める。
const (
	// CauseAutoMergeUnavailable は、GitHub Free の非公開リポジトリでは Auto-merge を使えず、GitHub が更新を受け付けて値を変えないこと。
	CauseAutoMergeUnavailable PossibleCauseKind = iota + 1
	// CauseWikiUnavailable は、GitHub Free の非公開リポジトリでは Wiki を使えず、GitHub が更新を受け付けて値を変えないこと。
	CauseWikiUnavailable
	// CauseEnvironmentCreatedByWorkflow は、削除のあとに Environment を参照するワークフローが動き、GitHub が同じ名前の Environment を作ったこと。
	CauseEnvironmentCreatedByWorkflow
	// CauseProcessingNotFinished は、受け付けたあとの GitHub の処理が終わっておらず、取得に値を反映していないこと。
	// この種類は事実に持たず、更新エンドポイントの契約の ProcessedAfterAcceptance から導く。
	CauseProcessingNotFinished
)

// PossibleCauseKinds は、すべての原因の候補の種類を宣言の並びで返す。種類を別の形式 (表示の文言) にも持つとき、足し忘れをテストで検出するために使う。
func PossibleCauseKinds() []PossibleCauseKind {
	return []PossibleCauseKind{CauseAutoMergeUnavailable, CauseWikiUnavailable, CauseEnvironmentCreatedByWorkflow, CauseProcessingNotFinished}
}

// CauseWhen は、key の期待値が desired のときに、種類 kind の原因の候補を添える事実を返す。
func CauseWhen(key setting.Key, kind PossibleCauseKind, desired setting.Value) PossibleCause {
	return PossibleCause{setting: key, kind: kind, desired: desired}
}

// Setting は、候補を添える設定を返す。
func (c PossibleCause) Setting() setting.Key {
	return c.setting
}

// Kind は、原因の候補の種類を返す。
func (c PossibleCause) Kind() PossibleCauseKind {
	return c.kind
}

// Applies は、期待値 desired の管理設定に、この候補を添えるかを返す。
func (c PossibleCause) Applies(desired setting.Value) bool {
	return desired.Equal(c.desired)
}
