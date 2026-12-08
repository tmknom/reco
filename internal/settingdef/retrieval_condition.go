package settingdef

import (
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// RetrievalUnderUpperState は上位の設定の状態の取得条件で、下位の設定は、上位の設定が求める状態のあいだだけ GitHub が値を返すこと。
// 上位が求める状態を離れたとき、GitHub が下位の値を保つか捨てるかを伴う。上位が観測不能なら下位も同じ理由で観測不能になることは、
// どの取得条件にも共通の規則のため属性に持たない。
// フィールドを公開しないのは、捨てる形だけが副作用の種類を持つ状態を、KeptOutside と DiscardedOutside を通してしか作れなくするため。
type RetrievalUnderUpperState struct {
	lower    setting.Key
	upper    setting.Key
	required RequiredState
	// discards は、状態の外で GitHub が下位の値を捨てる形であること。偽は保つ形。
	discards bool
	// discardedKind は、捨てる形だけが持つ、捨てる副作用の種類。
	discardedKind SideEffectKind
}

// RetrievalInVisibility は公開範囲の取得条件で、設定がリポジトリの公開範囲 UnavailableIn で観測できないこと。reco は公開範囲を変えない。
type RetrievalInVisibility struct {
	Setting setting.Key
	// UnavailableIn は、設定を観測できない公開範囲。
	UnavailableIn repository.Visibility
	Meaning       VisibilityMeaning
}

// VisibilityMeaning は、公開範囲の取得条件が観測できない理由。宣言から外させる直し方の説明が、この区別で変わる。
type VisibilityMeaning int

// ゼロ値を定義済みの意味と取り違えないよう 1 から始める。
const (
	// VisibilityNotAppliedByGitHub は、GitHub がその公開範囲のリポジトリに設定を適用しないこと。
	VisibilityNotAppliedByGitHub VisibilityMeaning = iota + 1
	// VisibilityNotManagedByReco は、GitHub は設定を持ち得るが、reco がその公開範囲のリポジトリで設定を扱わないこと。
	VisibilityNotManagedByReco
)

// RetrievalUnderParent は属する先の存在の取得条件で、Setting の形の設定は、属する先のリポジトリリソース (種類 Parent) が存在しないと観測できないこと。
type RetrievalUnderParent struct {
	Setting setting.Key
	Parent  setting.Key
}

// KeptOutside は、lower は upper が状態 required のあいだだけ観測でき、状態の外でも GitHub が lower の値を保つ取得条件を返す。
// 値を保つため、upper を状態 required に入れる変更で lower の効力の再開が起きる。
func KeptOutside(lower, upper setting.Key, required RequiredState) RetrievalUnderUpperState {
	return RetrievalUnderUpperState{lower: lower, upper: upper, required: required}
}

// DiscardedOutside は、lower は upper が状態 required のあいだだけ観測でき、状態を離れると GitHub が lower の値を捨てる取得条件を返す。
// kind は、捨てることを変更に伴う副作用として示すときの種類である。
func DiscardedOutside(lower, upper setting.Key, required RequiredState, kind SideEffectKind) RetrievalUnderUpperState {
	return RetrievalUnderUpperState{lower: lower, upper: upper, required: required, discards: true, discardedKind: kind}
}

// Lower は、下位の設定を返す。
func (c RetrievalUnderUpperState) Lower() setting.Key {
	return c.lower
}

// Upper は、上位の設定を返す。
func (c RetrievalUnderUpperState) Upper() setting.Key {
	return c.upper
}

// Required は、下位の設定を観測できる、上位の設定の状態を返す。
func (c RetrievalUnderUpperState) Required() RequiredState {
	return c.required
}

// DiscardedSideEffect は、状態の外で GitHub が下位の値を捨てる形なら、捨てる副作用の種類と真を返す。保つ形なら偽を返す。
func (c RetrievalUnderUpperState) DiscardedSideEffect() (SideEffectKind, bool) {
	return c.discardedKind, c.discards
}
