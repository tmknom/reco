package github

import "github.com/tmknom/reco/internal/invariant"

// UnavailableReason は、観測不能の理由。
type UnavailableReason int

// ゼロ値を定義済みの理由と取り違えないよう 1 から始める。
const (
	// UnavailableActionsDisabled は、GitHub Actions が無効であることを表す。
	UnavailableActionsDisabled UnavailableReason = iota + 1
	// UnavailableNotInUse は、Actions 許可ポリシーが selected でないことを表す。
	UnavailableNotInUse
	// UnavailablePublicRepository は、リポジトリが公開であることを表す。
	UnavailablePublicRepository
	// UnavailableEnvironmentAbsent は、属する先の Environment が存在しないことを表す。
	UnavailableEnvironmentAbsent
	// UnavailableExistenceUnknown は、引いた名前と同じ名前のリポジトリリソースはないが、同じかどうかを判定できない名前のリポジトリリソースがあることを表す。
	UnavailableExistenceUnknown
	// UnavailablePrivateRepository は、リポジトリが非公開であることを表す。
	UnavailablePrivateRepository
	// UnavailableUninterpretedParts は、リポジトリリソースの値が、reco の解釈しない部分を含むことを表す。
	// 値の中の列挙の項目に GitHub が reco の知らない値を返したことも、解釈しない部分に数えてこの理由にする。
	UnavailableUninterpretedParts
	// UnavailableUnknownValue は、GitHub が値を足し得る列挙の設定に、GitHub が reco の知らない値を返したことを表す。
	// 値が要素の集合なら、どれか一つの要素の列挙の項目が知らない値であることを含む。
	// 上位の設定が知らない値のために取得条件を判断できない設定も、上位の設定と同じくこの理由にする。
	// 状態をフィールドの組で返す設定に、どのフィールドも型どおりで reco の意味を知らない組を返したことも含む。
	UnavailableUnknownValue
	// UnavailableNotReturned は、公式の仕様が省略を許す値を、GitHub が応答に含めなかったことを表す。
	UnavailableNotReturned
	// UnavailableDefaultSetupNotConfigured は、CodeQL Default setup が未構成であることを表す。
	UnavailableDefaultSetupNotConfigured
)

// UnavailableReasons は、すべての観測不能の理由を宣言の並びで返す。理由を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func UnavailableReasons() []UnavailableReason {
	return []UnavailableReason{UnavailableActionsDisabled, UnavailableNotInUse, UnavailablePublicRepository, UnavailableEnvironmentAbsent, UnavailableExistenceUnknown, UnavailablePrivateRepository, UnavailableUninterpretedParts, UnavailableUnknownValue, UnavailableNotReturned, UnavailableDefaultSetupNotConfigured}
}

// SettingObservation は、一つの設定の観測結果で、観測値か、理由を伴う観測不能のどちらか一方を持つ。
// 値と理由を両方持つ状態を作れないよう、フィールドを公開せずコンストラクタでだけ作る。
// どちらも持たないゼロ値は作れるが、観測値としては読めず、理由を読もうとすると止まる。
type SettingObservation[T any] struct {
	value    T
	observed bool
	reason   UnavailableReason
}

// Observed は、観測値を持つ設定の観測結果を作る。
func Observed[T any](value T) SettingObservation[T] {
	return SettingObservation[T]{value: value, observed: true}
}

// Unavailable は、理由 reason により観測不能だった設定の観測結果を作る。
func Unavailable[T any](reason UnavailableReason) SettingObservation[T] {
	return SettingObservation[T]{reason: reason}
}

// Value は観測値と真を返す。観測不能のときは T のゼロ値と偽を返し、呼び出し側に値として読む前の確認を強いる。
func (o SettingObservation[T]) Value() (T, bool) {
	return o.value, o.observed
}

// UnavailableReason は観測不能の理由を返す。観測値を持つとき、およびゼロ値では止まる。
// Observed は理由を持たないため、理由がないことだけで両方を検出できる。
func (o SettingObservation[T]) UnavailableReason() UnavailableReason {
	if o.reason == 0 {
		return invariant.Violated[UnavailableReason]("github: setting observation is not unavailable")
	}
	return o.reason
}

// HasUnknownValue は、GitHub が reco の知らない値を返したことを理由とする観測不能かを返す。観測値なら偽を返す。
// 値を読む前に Value で確かめる手順を利用者に負わせず、ゼロ値は UnavailableReason と同じく止まる。
func (o SettingObservation[T]) HasUnknownValue() bool {
	if o.observed {
		return false
	}
	return o.UnavailableReason() == UnavailableUnknownValue
}

// enumObservation は、GitHub が値を足し得る列挙の文字列 s を parse で読み、知らない値ならその設定だけを観測不能にする。
// GitHub は API バージョンを変えずに列挙の値を足すため、知らない値を観測操作の失敗にしない。
func enumObservation[T any](s string, parse func(string) (T, bool)) SettingObservation[T] {
	if v, ok := parse(s); ok {
		return Observed(v)
	}
	return Unavailable[T](UnavailableUnknownValue)
}

// unavailableInPrivateRepository は、非公開のリポジトリでは取得できない設定について、観測した公開範囲 private から観測不能になる理由を返す。
// 読み取り要求を送るかもこの戻り値で決め、表す理由と送る条件を食い違わせない。
// 取得条件は設定ごとに確かめたもので、どちらの判定を使うかは設定ごとの観測の関数が選ぶ。
func unavailableInPrivateRepository(private bool) (reason UnavailableReason, unavailable bool) {
	if private {
		return UnavailablePrivateRepository, true
	}
	return 0, false
}

// unavailableInPublicRepository は、公開のリポジトリでは取得できない設定について、観測した公開範囲 private から観測不能になる理由を返す。
// 送る条件と使い分けは unavailableInPrivateRepository と同じ。
func unavailableInPublicRepository(private bool) (reason UnavailableReason, unavailable bool) {
	if !private {
		return UnavailablePublicRepository, true
	}
	return 0, false
}
