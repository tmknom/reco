package setting

import (
	"slices"
)

// OIDCSubjectCustomization は、OIDC トークンの subject クレームのカスタマイズである。3項目の組を一つの値として扱う。
type OIDCSubjectCustomization struct {
	UseDefault bool
	// IncludeClaimKeys は、subject を組み立てるクレームの key を、順序と重複を保ったまま並べる。
	// UseDefault が偽のときだけ意味を持ち、そのとき nil と長さ 0 は、どちらも空の並びを表す。
	IncludeClaimKeys []string
	// UseImmutableSubject は省略できる項目で、nil は期待値がこの項目を宣言していないことを表す。観測値は必ず値を持つ。
	UseImmutableSubject *bool
}

// clone は、呼び出し側の書き換えが値に及ばないよう、key の並びと UseImmutableSubject の指す先を複製した値を返す。
func (c OIDCSubjectCustomization) clone() OIDCSubjectCustomization {
	c.IncludeClaimKeys = slices.Clone(c.IncludeClaimKeys)
	if c.UseImmutableSubject != nil {
		immutable := *c.UseImmutableSubject
		c.UseImmutableSubject = &immutable
	}
	return c
}

// equal は、二つの値が同じ値かどうかを返す。key の並びは順序と重複まで比べ、UseDefault が真どうしでは GitHub が key を保存しないため比べない。
// UseImmutableSubject は、片方だけが省略していれば違う値とする。
func (c OIDCSubjectCustomization) equal(other OIDCSubjectCustomization) bool {
	if c.UseDefault != other.UseDefault {
		return false
	}
	if !c.UseDefault && !slices.Equal(c.IncludeClaimKeys, other.IncludeClaimKeys) {
		return false
	}
	if c.UseImmutableSubject == nil || other.UseImmutableSubject == nil {
		return c.UseImmutableSubject == other.UseImmutableSubject
	}
	return *c.UseImmutableSubject == *other.UseImmutableSubject
}
