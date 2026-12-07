package observation

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// UnavailableReason は、観測不能の理由。値を確かめられない理由 (UnverifiableReason) か、成り立たなかった取得条件のどちらか一方である。
// 取得条件は、種類ごとに持つ値が違うため、上位の設定の状態 (UpperSettingStateCondition)、公開範囲 (VisibilityCondition)、
// 属する先の存在 (ParentExistenceCondition) の三つの型で表す。二つを取り違えると適用可能性と観測し直しの判断を誤るため、型で分ける。
// 二つの観測不能が同じ理由によるかは == で判定できる。
//
//sumtype:decl
type UnavailableReason interface {
	// defined は、ゼロ値でない理由かを返す。この package の外の型が観測不能の理由を名乗れないようにする役も持つ。
	defined() bool
}

// UnverifiableReason は、値を確かめられない理由。reco が GitHub の返したものか返さなかったものを解釈できないことを表し、同じ対象リポジトリのほかの宣言では解消しない。
type UnverifiableReason int

// ゼロ値を定義済みの理由と取り違えないよう 1 から始める。
const (
	// UnverifiableUnknownValue は、GitHub が値を足し得る列挙の設定に、GitHub が reco の知らない値を返したことを表す。
	// 値が要素の集合なら、どれか一つの要素の列挙の項目が知らない値であることを含む。
	// 上位の設定が知らない値のために取得条件を判断できない設定も、上位の設定と同じくこの理由にする。
	// 状態をフィールドの組で返す設定に、どのフィールドも型どおりで reco の意味を知らない組を返したことも含む。
	UnverifiableUnknownValue UnverifiableReason = iota + 1
	// UnverifiableNotReturned は、公式の仕様が省略を許す値を、GitHub が応答に含めなかったことを表す。
	UnverifiableNotReturned
	// UnverifiableUninterpretedParts は、リポジトリリソースの値が、reco の解釈しない部分を含むことを表す。
	// 値の中の列挙の項目に GitHub が reco の知らない値を返したことも、解釈しない部分に数えてこの理由にする。
	UnverifiableUninterpretedParts
	// UnverifiableExistenceUnknown は、引いた名前と同じ名前のリポジトリリソースはないが、同じかどうかを判定できない名前のリポジトリリソースがあることを表す。
	UnverifiableExistenceUnknown
)

// UpperSettingStateCondition は、上位の設定がその設定の値を返す状態にないことによる取得条件。
type UpperSettingStateCondition struct {
	upper setting.Key
}

// VisibilityCondition は、リポジトリの公開範囲のために値を返さないことによる取得条件。reco は公開範囲を変えないため、宣言では成り立たせられない。
type VisibilityCondition struct {
	visibility Visibility
}

// ParentExistenceCondition は、属する先のリポジトリリソースが存在しないことによる取得条件。
type ParentExistenceCondition struct {
	parent setting.Key
}

// Visibility は、観測したリポジトリの公開範囲。
type Visibility int

// ゼロ値を定義済みの公開範囲と取り違えないよう 1 から始める。
const (
	// VisibilityPublic は、公開のリポジトリ。
	VisibilityPublic Visibility = iota + 1
	// VisibilityPrivate は、非公開のリポジトリ。
	VisibilityPrivate
)

// UnverifiableReasons は、すべての値を確かめられない理由を宣言の並びで返す。理由を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func UnverifiableReasons() []UnverifiableReason {
	return []UnverifiableReason{UnverifiableUnknownValue, UnverifiableNotReturned, UnverifiableUninterpretedParts, UnverifiableExistenceUnknown}
}

// RetrievalConditions は、reco が観測不能の理由にするすべての取得条件を返す。取得条件を別の形式 (JSON の語、表示の文言) にも持つとき、足し忘れをテストで検出するために使う。
// 取得条件は設定の識別を持ち、列挙のように exhaustive で網羅を検査できないため、作れる条件をこの一覧に限り、一覧にない条件はコンストラクタが止める。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func RetrievalConditions() []UnavailableReason {
	conditions := make([]UnavailableReason, 0, len(upperSettings())+2+len(parentKinds()))
	for _, upper := range upperSettings() {
		conditions = append(conditions, UpperSettingStateCondition{upper: upper})
	}
	conditions = append(conditions, VisibilityCondition{visibility: VisibilityPublic}, VisibilityCondition{visibility: VisibilityPrivate})
	for _, parent := range parentKinds() {
		conditions = append(conditions, ParentExistenceCondition{parent: parent})
	}
	return conditions
}

// UpperSettingState は、上位の設定 upper がその設定の値を返す状態にないことによる取得条件を返す。
// 上位の設定に当たらない設定は、取得条件の一覧にない条件になるため止まる。
func UpperSettingState(upper setting.Key) UpperSettingStateCondition {
	if !slices.Contains(upperSettings(), upper) {
		return invariant.Violated[UpperSettingStateCondition]("observation: %s is not an upper setting of a retrieval condition", upper)
	}
	return UpperSettingStateCondition{upper: upper}
}

// RepositoryVisibility は、リポジトリが公開範囲 observed であるために値を返さないことによる取得条件を返す。定義にない公開範囲では止まる。
func RepositoryVisibility(observed Visibility) VisibilityCondition {
	if observed != VisibilityPublic && observed != VisibilityPrivate {
		return invariant.Violated[VisibilityCondition]("observation: undefined visibility %d", observed)
	}
	return VisibilityCondition{visibility: observed}
}

// ParentExistence は、属する先のリポジトリリソース (種類 parent) が存在しないことによる取得条件を返す。
// ほかの設定が属する種類でなければ、取得条件の一覧にない条件になるため止まる。
func ParentExistence(parent setting.Key) ParentExistenceCondition {
	if !slices.Contains(parentKinds(), parent) {
		return invariant.Violated[ParentExistenceCondition]("observation: %s is not a parent of a retrieval condition", parent)
	}
	return ParentExistenceCondition{parent: parent}
}

// UnavailableInPrivateRepository は、非公開のリポジトリでは取得できない設定について、観測した公開範囲 private から観測不能になる理由を返す。
// 読み取り要求を送るかもこの戻り値で決め、表す理由と送る条件を食い違わせない。
// 取得条件は設定ごとに確かめたもので、どちらの判定を使うかは設定ごとの観測の関数が選ぶ。
func UnavailableInPrivateRepository(private bool) (reason UnavailableReason, unavailable bool) {
	if private {
		return RepositoryVisibility(VisibilityPrivate), true
	}
	return nil, false
}

// UnavailableInPublicRepository は、公開のリポジトリでは取得できない設定について、観測した公開範囲 private から観測不能になる理由を返す。
// 送る条件と使い分けは UnavailableInPrivateRepository と同じ。
func UnavailableInPublicRepository(private bool) (reason UnavailableReason, unavailable bool) {
	if !private {
		return RepositoryVisibility(VisibilityPublic), true
	}
	return nil, false
}

func (r UnverifiableReason) defined() bool {
	return r != 0
}

func (c UpperSettingStateCondition) defined() bool {
	return c.upper != ""
}

// Upper は、条件に関わる上位の設定を返す。
func (c UpperSettingStateCondition) Upper() setting.Key {
	return c.upper
}

func (c VisibilityCondition) defined() bool {
	return c.visibility != 0
}

// Visibility は、観測した公開範囲を返す。
func (c VisibilityCondition) Visibility() Visibility {
	return c.visibility
}

func (c ParentExistenceCondition) defined() bool {
	return c.parent != ""
}

// Parent は、条件に関わる属する先のリポジトリリソースの種類を返す。
func (c ParentExistenceCondition) Parent() setting.Key {
	return c.parent
}

// upperSettings は、ほかの設定の取得条件になる上位の設定を返す。どの設定がどの上位の設定に当たるかは、設定ごとの設計の「観測」が定める。
func upperSettings() []setting.Key {
	return []setting.Key{setting.ActionsEnabled, setting.AllowedActions, setting.DefaultSetupState}
}

// parentKinds は、ほかの設定が属するリポジトリリソースの種類を返す。
func parentKinds() []setting.Key {
	return []setting.Key{setting.EnvironmentResource}
}
