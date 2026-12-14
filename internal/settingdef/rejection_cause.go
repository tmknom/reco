package settingdef

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
)

// RejectionCause は拒否の候補の事実で、更新エンドポイントの種類 endpoint への更新要求が応答のステータス status で拒否されたときに、
// 種類 kind の原因の候補を添えること。送る設定や、その値の状態で、添える更新要求を限ることがある。
// 候補は GitHub の応答が示さない原因の推測で、対象のリポジトリが候補の条件に当たるかは確かめない (アーキテクチャ設計の更新操作の結果と期待状態の確認)。
// フィールドを公開しないのは、送る設定を持たずに状態だけを持つ事実を作らせないため。
type RejectionCause struct {
	endpoint UpdateEndpointKind
	status   int
	kind     PossibleCauseKind
	// sending は、添える更新要求が送らなければならない設定。nil なら送る設定で限らない。
	sending *setting.Key
	// sendingState は、sending に送る値が満たさなければならない状態。nil なら状態で限らない。
	sendingState *RequiredState
}

// RejectedBecause は、更新エンドポイントの種類 endpoint への更新要求がステータス status で拒否されたときに、種類 kind の原因の候補を添える事実を返す。
func RejectedBecause(endpoint UpdateEndpointKind, status int, kind PossibleCauseKind) RejectionCause {
	return RejectionCause{endpoint: endpoint, status: status, kind: kind}
}

// OnlyWhenSending は、添える更新要求を、key を送るものに限った事実を返す。
// 一つの更新エンドポイントが複数の設定を受け付け、拒否の原因が送った設定で決まるときに使う。
func (c RejectionCause) OnlyWhenSending(key setting.Key) RejectionCause {
	c.sending = &key
	return c
}

// OnlyWhenSendingState は、添える更新要求を、key を状態 state の値で送るものに限った事実を返す。
func (c RejectionCause) OnlyWhenSendingState(key setting.Key, state RequiredState) RejectionCause {
	c = c.OnlyWhenSending(key)
	c.sendingState = &state
	return c
}

// Kind は、原因の候補の種類を返す。
func (c RejectionCause) Kind() PossibleCauseKind {
	return c.kind
}

// Applies は、送る値 sent の更新要求がステータス status で拒否されたときに、この候補を添えるかを返す。
// 更新エンドポイントの種類は、事実を引く Definitions.RejectionCausesAt が比べる。
// 個別パターンの送る値は設定の値を持たないため、状態の条件を満たさない。
func (c RejectionCause) Applies(status int, sent []SentValue) bool {
	if status != c.status {
		return false
	}
	if c.sending == nil {
		return true
	}
	return slices.ContainsFunc(sent, func(v SentValue) bool {
		if v.unit.Key() != *c.sending {
			return false
		}
		if c.sendingState == nil {
			return true
		}
		value, ok := v.Value()
		return ok && c.sendingState.SatisfiedBy(value)
	})
}
