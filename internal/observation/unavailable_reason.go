package observation

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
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
	visibility repository.Visibility
}

// ParentExistenceCondition は、属する先のリポジトリリソースが存在しないことによる取得条件。
type ParentExistenceCondition struct {
	parent setting.Key
}

// UnverifiableReasons は、すべての値を確かめられない理由を宣言の並びで返す。理由を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func UnverifiableReasons() []UnverifiableReason {
	return []UnverifiableReason{UnverifiableUnknownValue, UnverifiableNotReturned, UnverifiableUninterpretedParts, UnverifiableExistenceUnknown}
}

// RetrievalConditions は、reco が観測不能の理由にするすべての取得条件を返す。取得条件を別の形式 (JSON の語、表示の文言) にも持つとき、足し忘れをテストで検出するために使う。
// 取得条件は設定の識別を持ち、列挙のように exhaustive で網羅を検査できないため、作れる条件を設定の定義の取得条件の事実から導いたこの一覧に限り、一覧にない条件はコンストラクタが止める。
// 並びは、上位の設定の状態 (事実の並びで上位の重複を除く)、公開範囲 (公開、非公開の順)、属する先の存在 (事実の並びで重複を除く) である。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func RetrievalConditions() []UnavailableReason {
	return retrievalConditionsOf(settingdef.All())
}

// retrievalConditionsOf は、設定の定義 d の取得条件の事実から、作れる取得条件を RetrievalConditions の並びで返す。
func retrievalConditionsOf(d settingdef.Definitions) []UnavailableReason {
	var conditions []UnavailableReason
	for _, c := range d.UpperStateRetrievals {
		if condition := (UpperSettingStateCondition{upper: c.Upper()}); !slices.Contains(conditions, UnavailableReason(condition)) {
			conditions = append(conditions, condition)
		}
	}
	for _, v := range []repository.Visibility{repository.VisibilityPublic, repository.VisibilityPrivate} {
		if hasVisibilityRetrieval(d, v) {
			conditions = append(conditions, VisibilityCondition{visibility: v})
		}
	}
	for _, c := range d.ParentRetrievals {
		if condition := (ParentExistenceCondition{parent: c.Parent}); !slices.Contains(conditions, UnavailableReason(condition)) {
			conditions = append(conditions, condition)
		}
	}
	return conditions
}

// UpperSettingState は、上位の設定 upper がその設定の値を返す状態にないことによる取得条件を返す。
// 設定の定義の上位の設定の状態の取得条件で上位に当たらない設定は、取得条件の一覧にない条件になるため止まる。
func UpperSettingState(upper setting.Key) UpperSettingStateCondition {
	if len(settingdef.All().UpperStateRetrievalsUnder(upper)) == 0 {
		return invariant.Violated[UpperSettingStateCondition]("observation: %s is not an upper setting of a retrieval condition", upper)
	}
	return UpperSettingStateCondition{upper: upper}
}

// RepositoryVisibility は、リポジトリが公開範囲 observed であるために値を返さないことによる取得条件を返す。
// 設定の定義の公開範囲の取得条件に、その公開範囲で観測できない設定がなければ、取得条件の一覧にない条件になるため止まる。
func RepositoryVisibility(observed repository.Visibility) VisibilityCondition {
	if !hasVisibilityRetrieval(settingdef.All(), observed) {
		return invariant.Violated[VisibilityCondition]("observation: no setting is unavailable in visibility %d", observed)
	}
	return VisibilityCondition{visibility: observed}
}

// ParentExistence は、属する先のリポジトリリソース (種類 parent) が存在しないことによる取得条件を返す。
// 設定の定義の属する先の存在の取得条件で属する先に当たらない種類は、取得条件の一覧にない条件になるため止まる。
func ParentExistence(parent setting.Key) ParentExistenceCondition {
	if !slices.ContainsFunc(settingdef.All().ParentRetrievals, func(c settingdef.RetrievalUnderParent) bool { return c.Parent == parent }) {
		return invariant.Violated[ParentExistenceCondition]("observation: %s is not a parent of a retrieval condition", parent)
	}
	return ParentExistenceCondition{parent: parent}
}

// UnavailableForVisibility は、設定 key について、観測した公開範囲 private から、公開範囲の取得条件のために観測不能になる理由と真を返す。観測できる公開範囲なら偽を返す。
// 観測できない公開範囲は、設定の定義の公開範囲の取得条件 (上位の連なりから引き継ぐものを含む) から引く。
// GitHub Access は読み取り要求を送るかもこの戻り値で決め、表す理由と送る条件を食い違わせない。
// 公開範囲の取得条件を持たない設定では、設定の定義と GitHub Access が食い違っているため止まる。
func UnavailableForVisibility(key setting.Key, private bool) (UnavailableReason, bool) {
	c, ok := settingdef.All().VisibilityRetrievalOf(key)
	if !ok {
		return invariant.Violated[UnavailableReason]("observation: %s has no visibility retrieval condition", key), false
	}
	observed := repository.VisibilityPublic
	if private {
		observed = repository.VisibilityPrivate
	}
	if c.UnavailableIn != observed {
		return nil, false
	}
	return RepositoryVisibility(observed), true
}

// hasVisibilityRetrieval は、設定の定義 d に、公開範囲 v で観測できない設定の取得条件があるかを返す。
func hasVisibilityRetrieval(d settingdef.Definitions, v repository.Visibility) bool {
	return slices.ContainsFunc(d.VisibilityRetrievals, func(c settingdef.RetrievalInVisibility) bool { return c.UnavailableIn == v })
}

func (r UnverifiableReason) defined() bool {
	return r != 0
}

func (c UpperSettingStateCondition) defined() bool {
	return c.upper != ""
}

// Upper は、条件に関わる上位の設定を返す。
// コンストラクタを通さないゼロ値は上位の設定を持たず、空の設定を上位の設定として読ませないよう止まる。
func (c UpperSettingStateCondition) Upper() setting.Key {
	if !c.defined() {
		return invariant.Violated[setting.Key]("observation: zero upper setting state condition has no upper setting")
	}
	return c.upper
}

func (c VisibilityCondition) defined() bool {
	return c.visibility != 0
}

// Visibility は、観測した公開範囲を返す。
func (c VisibilityCondition) Visibility() repository.Visibility {
	return c.visibility
}

func (c ParentExistenceCondition) defined() bool {
	return c.parent != ""
}

// Parent は、条件に関わる属する先のリポジトリリソースの種類を返す。
// コンストラクタを通さないゼロ値は属する先を持たず、空の種類を属する先として読ませないよう止まる。
func (c ParentExistenceCondition) Parent() setting.Key {
	if !c.defined() {
		return invariant.Violated[setting.Key]("observation: zero parent existence condition has no parent")
	}
	return c.parent
}
