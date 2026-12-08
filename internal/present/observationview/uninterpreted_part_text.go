package observationview

import (
	"strconv"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
)

// UninterpretedPartText は、解釈しなかったもの一つを、種類と、引用符で囲んでエスケープした名前の一行で返す。
// show と変更計画の表示が同じ形を使う。
// 名前は GitHub が返した任意の文字列のため、strconv.Quote で改行や表示の向きを変える文字をエスケープし、一行に収める。
func UninterpretedPartText(p observation.UninterpretedPart) string {
	name := strconv.Quote(p.Name)
	switch p.Kind {
	case observation.UninterpretedTarget:
		return "target: " + name
	case observation.UninterpretedEnforcement:
		return "enforcement: " + name
	case observation.UninterpretedConditionsKey:
		return "conditions key: " + name
	case observation.UninterpretedBypassActorType:
		return "bypass actor type: " + name
	case observation.UninterpretedBypassMode:
		return "bypass mode: " + name
	case observation.UninterpretedBypassActorKey:
		return "bypass actor key: " + name
	case observation.UninterpretedRuleType:
		return "rule type: " + name
	case observation.UninterpretedRuleKey:
		return string(p.Rule) + " key: " + name
	case observation.UninterpretedRuleParameter:
		return string(p.Rule) + " parameter: " + name
	case observation.UninterpretedProtectionRuleType:
		return "protection rule type: " + name
	case observation.UninterpretedFieldNotReturned:
		return "field not returned: " + name
	}
	return invariant.UnhandledCase[string](p.Kind)
}
