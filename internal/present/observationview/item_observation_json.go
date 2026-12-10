package observationview

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// ItemObservation は、存在するリポジトリリソースの一覧の要素の、値の観測結果。一覧にあることが存在を示すため、存在を持たない。
// 存在しない値や存在を確かめられない理由を渡せないよう、存在を確かめた要素の型からだけ作る。
type ItemObservation struct {
	Value             any    `json:"value,omitempty"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
}

// VariableItemObservation は、存在する Variable v の値の観測結果を返す。
func VariableItemObservation(v observation.Variable) ItemObservation {
	// 値の形を EncodeValue の一か所で決めるため、設定の観測結果と同じ経路で JSON の値にする
	_, value := EncodeValue(setting.RepositoryVariable, setting.VariableValue(v.Value))
	return ItemObservation{Value: value}
}

// RulesetItemObservation は、存在する Ruleset r の値の観測結果を返す。解釈しない部分を含むなら、その名前を出さずに理由だけを持つ。
func RulesetItemObservation(r observation.Ruleset) ItemObservation {
	if value, ok := r.Value(); ok {
		return ItemObservation{Value: encodeRuleset(value)}
	}
	return ItemObservation{UnavailableReason: unverifiableReason(observation.UnverifiableUninterpretedParts)}
}
