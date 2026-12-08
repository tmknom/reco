package setting

import "github.com/tmknom/reco/internal/invariant"

// OptionalItem は、設定グループのうち期待値が省略できる項目。値は YAML 設定のキー。
// 項目ごとの省略の判定、読み取り、取り除きは default のない switch で書き、項目を足したときに lint の exhaustive が足し忘れを報告するようにする。
type OptionalItem string

const (
	OIDCSubjectUseImmutableSubject OptionalItem = "use_immutable_subject"
)

// oidcSubjectOptionalItems は、subject のカスタマイズが持つ省略できる項目を、変更計画に示す順で並べる。
var oidcSubjectOptionalItems = []OptionalItem{OIDCSubjectUseImmutableSubject}

// OmittedItems は、期待値 v が省略した、省略できる項目を返す。省略できる項目を持たない種別では nil を返す。
func (v Value) OmittedItems() []OptionalItem {
	if v.kind != kindOIDCSubjectCustomization {
		return nil
	}
	return v.customization.omittedItems()
}

// Item は、観測値 v の項目 item の値を返す。観測値は必ず項目を持つため、項目を省略した値では止まる。
func (v Value) Item(item OptionalItem) Value {
	switch item {
	case OIDCSubjectUseImmutableSubject:
		immutable := v.OIDCSubjectCustomization().UseImmutableSubject
		if immutable == nil {
			return invariant.Violated[Value]("setting: value omits %s", item)
		}
		return BoolValue(*immutable)
	}
	return invariant.UnhandledCase[Value](item)
}

// WithItemsDeclaredIn は、declared が省略した設定グループの項目を v から除いた値を返す。
// 期待値が省略した項目を、比べもせず変更計画に示しもしない値にするため。
// 種別ごとに使わないフィールドはゼロ値のため、種別で分岐しない。省略しても GitHub が値を保持する項目だけを除き、ほかの種別の値はそのまま返る。
func (v Value) WithItemsDeclaredIn(declared Value) Value {
	v.customization = v.customization.withItemsDeclaredIn(declared.customization)
	return v
}

// omittedItems は、c が省略した項目を返す。
func (c OIDCSubjectCustomization) omittedItems() []OptionalItem {
	var omitted []OptionalItem
	for _, item := range oidcSubjectOptionalItems {
		if c.omits(item) {
			omitted = append(omitted, item)
		}
	}
	return omitted
}

// withItemsDeclaredIn は、declared が省略した項目を c から除いた値を返す。
func (c OIDCSubjectCustomization) withItemsDeclaredIn(declared OIDCSubjectCustomization) OIDCSubjectCustomization {
	for _, item := range declared.omittedItems() {
		c = c.without(item)
	}
	return c
}

// omits は、c が項目 item を省略したかを返す。
func (c OIDCSubjectCustomization) omits(item OptionalItem) bool {
	switch item {
	case OIDCSubjectUseImmutableSubject:
		return c.UseImmutableSubject == nil
	}
	return invariant.UnhandledCase[bool](item)
}

// without は、c から項目 item を除いた値を返す。
func (c OIDCSubjectCustomization) without(item OptionalItem) OIDCSubjectCustomization {
	switch item {
	case OIDCSubjectUseImmutableSubject:
		c.UseImmutableSubject = nil
		return c
	}
	return invariant.UnhandledCase[OIDCSubjectCustomization](item)
}
