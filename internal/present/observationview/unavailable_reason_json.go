package observationview

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// UnavailableReason は、観測不能の理由 reason を、JSON の語と、理由が関わる設定の識別で返す。関わる設定を伴わない理由では nil を返す。
// 語は理由の種類と、設定によらない列挙 (値を確かめられない理由、公開範囲) だけから決める (JSON 出力の設計規約の「理由の語は設定の名前を含めない」)。
func UnavailableReason(reason observation.UnavailableReason) (string, []Identifier) {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		return unverifiableReason(reason), nil
	case observation.UpperSettingStateCondition:
		// 上位の設定は識別をキーだけで作る。名前を要する上位の設定 (リポジトリリソースの中の設定) は、名前なしで出さないよう RepositorySettingUnit が止める
		return "not_used_by_upper_setting", []Identifier{IdentifierOf(setting.RepositorySettingUnit(reason.Upper()))}
	case observation.VisibilityCondition:
		switch reason.Visibility() {
		case repository.VisibilityPublic:
			return "public_repository", nil
		case repository.VisibilityPrivate:
			return "private_repository", nil
		}
	case observation.ParentExistenceCondition:
		// 属する先がどれかは、観測不能な要素自身の識別の名前から読めるため、関わる設定に出さない
		return "parent_absent", nil
	}
	return invariant.UnhandledCase[string](reason), nil
}

// reasonWithoutRelatedSettings は、関わる設定を出さない所 (リポジトリリソースの一覧) に置く、観測不能の理由 reason の語を返す。
// 関わる設定を伴う理由は、語だけでは何のために観測できないかを示せないため止まる。
func reasonWithoutRelatedSettings(reason observation.UnavailableReason) string {
	word, related := UnavailableReason(reason)
	if related != nil {
		return invariant.Violated[string]("observationview: %s with related settings is placed where they are not shown", word)
	}
	return word
}

func unverifiableReason(reason observation.UnverifiableReason) string {
	switch reason {
	case observation.UnverifiableUnknownValue:
		return "unknown_value"
	case observation.UnverifiableNotReturned:
		return "not_returned"
	case observation.UnverifiableUninterpretedParts:
		return "uninterpreted_parts"
	case observation.UnverifiableExistenceUnknown:
		return "existence_unknown"
	}
	return invariant.UnhandledCase[string](reason)
}
