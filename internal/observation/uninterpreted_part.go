package observation

import (
	"github.com/tmknom/reco/internal/setting"
)

// UninterpretedPart は、リポジトリリソースの値か中の設定のうち reco が解釈しなかったもの一つ。
type UninterpretedPart struct {
	Kind UninterpretedKind
	// Rule は、Kind が UninterpretedRuleKey か UninterpretedRuleParameter のときだけ、そのルール型を持つ。
	Rule setting.RulesetRuleType
	// Name は、GitHub が返した値かキーの名前をそのまま持ち、任意の文字を含み得る。Kind が UninterpretedFieldNotReturned のときだけ、返らなかったフィールドの経路を持つ。
	Name string
}

// UninterpretedKind は、解釈しなかったものの種類。
type UninterpretedKind int

// ゼロ値を定義済みの種類と取り違えないよう 1 から始める。
const (
	// UninterpretedTarget は、branch と tag 以外の target の値。
	UninterpretedTarget UninterpretedKind = iota + 1
	// UninterpretedEnforcement は、disabled、active、evaluate 以外の enforcement の値。GitHub が値を足し得る列挙で、足された値の意味を reco は知らない。
	UninterpretedEnforcement
	// UninterpretedConditionsKey は、conditions か ref_name の reco が読まないキー。ref_name の中のキーは ref_name.<キー> の名前で持つ。
	UninterpretedConditionsKey
	// UninterpretedBypassActorType は、reco が扱わない actor_type の値。
	UninterpretedBypassActorType
	// UninterpretedBypassMode は、reco が扱わない bypass_mode の値。
	UninterpretedBypassMode
	// UninterpretedBypassActorKey は、Bypass の要素の reco が読まないキー。
	UninterpretedBypassActorKey
	// UninterpretedRuleType は、reco が扱わないルール型。
	UninterpretedRuleType
	// UninterpretedRuleKey は、reco が扱うルール型の要素の reco が読まないキー。
	UninterpretedRuleKey
	// UninterpretedRuleParameter は、reco が扱うルール型の、値を解釈しないか reco が読まないパラメータ。
	UninterpretedRuleParameter
	// UninterpretedProtectionRuleType は、Environment の保護ルールのうち、wait_timer、required_reviewers、branch_policy 以外の type。
	UninterpretedProtectionRuleType
	// UninterpretedFieldNotReturned は、公式の仕様が省略を許すのに、GitHub が返さなかったフィールド。
	UninterpretedFieldNotReturned
)
