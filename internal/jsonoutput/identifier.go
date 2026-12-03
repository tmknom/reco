// Package jsonoutput は、設定の識別、設定の値、観測結果を、JSON 出力の形にする。
//
// 出力用の型は、使う側が要素の型に埋め込んで並べる (例：struct{ Identifier; Observation })。
// MarshalJSON を持たせないのは、埋め込むとフィールドを並べられず、内側の json.Marshal が HTML 向けのエスケープをするため。
package jsonoutput

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// Identifier は、設定かリポジトリリソースの識別。名前に . が入り得るため、キーと名前を連結せず別のフィールドで持つ。
// どの名前を持つかは Key の形で決まり、持たない名前のフィールドは出さない。
type Identifier struct {
	Key         string  `json:"key"`
	Environment *string `json:"environment,omitempty"`
	Variable    *string `json:"variable,omitempty"`
	Ruleset     *string `json:"ruleset,omitempty"`
}

// ResourceNames は、識別のうち名前で区別する要素の名前。Key の形が持たない名前は空にする。
type ResourceNames struct {
	Environment string
	Variable    string
	Ruleset     string
}

// IdentifierOf は、管理の単位 unit の識別を、宣言の綴りの名前で返す。
func IdentifierOf(unit setting.Unit) Identifier {
	return IdentifierWithNames(unit.Key, ResourceNames{
		Environment: unit.Environment.String(),
		Variable:    unit.Variable.String(),
		Ruleset:     unit.Ruleset.String(),
	})
}

// IdentifierWithNames は、key と、GitHub が返した綴りの名前 names の識別を返す。
// key の形と名前の有無が食い違う識別は、どの設定か決まらないため、止まる。
func IdentifierWithNames(key setting.Key, names ResourceNames) Identifier {
	if (names.Environment != "") != key.HasEnvironmentName() || (names.Variable != "") != key.HasVariableName() || (names.Ruleset != "") != key.HasRulesetName() {
		return invariant.Violated[Identifier]("jsonoutput: key %q has mismatched names (environment %q, variable %q, ruleset %q)", key, names.Environment, names.Variable, names.Ruleset)
	}
	return Identifier{
		Key:         string(key),
		Environment: optionalName(names.Environment),
		Variable:    optionalName(names.Variable),
		Ruleset:     optionalName(names.Ruleset),
	}
}

// optionalName は、空の名前を、フィールドを出さない nil にする。
func optionalName(name string) *string {
	if name == "" {
		return nil
	}
	return &name
}
