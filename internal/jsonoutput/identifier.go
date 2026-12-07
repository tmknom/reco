// Package jsonoutput は、設定の識別、設定の値、観測結果を、JSON 出力の形にする。
//
// 出力用の型は、使う側が要素の型に埋め込んで並べる (例：struct{ Identifier; Observation })。
// MarshalJSON を持たせないのは、埋め込むとフィールドを並べられず、内側の json.Marshal が HTML 向けのエスケープをするため。
package jsonoutput

import (
	"github.com/tmknom/reco/internal/observation"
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

// IdentifierOf は、管理の単位 unit の識別を、宣言の綴りの名前で返す。
func IdentifierOf(unit setting.Unit) Identifier {
	return Identifier{
		Key:         string(unit.Key()),
		Environment: optionalName(unit.Environment().String()),
		Variable:    optionalName(unit.Variable().String()),
		Ruleset:     optionalName(unit.Ruleset().String()),
	}
}

// EnvironmentSettingIdentifier は、Environment の中の設定の観測結果 s の識別を、GitHub が返した綴りの Environment の名前で返す。
func EnvironmentSettingIdentifier(s observation.EnvironmentSetting) Identifier {
	name := s.EnvironmentName()
	return Identifier{Key: string(s.Key()), Environment: &name}
}

// optionalName は、空の名前を、フィールドを出さない nil にする。
func optionalName(name string) *string {
	if name == "" {
		return nil
	}
	return &name
}
