package observation

import "github.com/tmknom/reco/internal/invariant"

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

// Unavailable は、理由 reason により観測不能だった設定の観測結果を作る。理由を持たない観測不能は作らずに止まる。
func Unavailable[T any](reason UnavailableReason) SettingObservation[T] {
	if reason == nil || !reason.defined() {
		return invariant.Violated[SettingObservation[T]]("observation: unavailable without a reason: %#v", reason)
	}
	return SettingObservation[T]{reason: reason}
}

// OfEnum は、GitHub が値を足し得る列挙の文字列 s を parse で読み、知らない値ならその設定だけを観測不能にする。
// GitHub は API バージョンを変えずに列挙の値を足すため、知らない値を観測操作の失敗にしない。
func OfEnum[T any](s string, parse func(string) (T, bool)) SettingObservation[T] {
	if v, ok := parse(s); ok {
		return Observed(v)
	}
	return Unavailable[T](UnverifiableUnknownValue)
}

// OfOptional は、公式の仕様が省略を許す値 value を、GitHub が返したか returned で観測結果にする。返らなかった値は既定値で補わず、観測不能にする。
// 欠落そのものが仕様の範囲にあるため、観測操作の失敗にはしない。
func OfOptional[T any](value T, returned bool) SettingObservation[T] {
	if !returned {
		return Unavailable[T](UnverifiableNotReturned)
	}
	return Observed(value)
}

// OfOptionalEnum は、公式の仕様が省略を許し、GitHub が値を足し得る列挙の文字列 s を、GitHub が返したか returned と parse で観測結果にする。
func OfOptionalEnum[T any](s string, returned bool, parse func(string) (T, bool)) SettingObservation[T] {
	if !returned {
		return Unavailable[T](UnverifiableNotReturned)
	}
	return OfEnum(s, parse)
}

// Convert は、設定ごとの型の観測結果 o を、convert で別の型の観測結果に写す。観測不能は同じ理由のまま写し、どちらも持たないゼロ値は止まる。
func Convert[T, U any](o SettingObservation[T], convert func(T) U) SettingObservation[U] {
	if v, ok := o.Value(); ok {
		return Observed(convert(v))
	}
	return Unavailable[U](o.UnavailableReason())
}

// Value は観測値と真を返す。観測不能のときは T のゼロ値と偽を返し、呼び出し側に値として読む前の確認を強いる。
func (o SettingObservation[T]) Value() (T, bool) {
	return o.value, o.observed
}

// UnavailableReason は観測不能の理由を返す。観測値を持つとき、およびゼロ値では止まる。
// Observed は理由を持たないため、理由がないことだけで両方を検出できる。
func (o SettingObservation[T]) UnavailableReason() UnavailableReason {
	if o.reason == nil {
		return invariant.Violated[UnavailableReason]("observation: setting observation is not unavailable")
	}
	return o.reason
}

// HasUnknownValue は、GitHub が reco の知らない値を返したことを理由とする観測不能かを返す。観測値なら偽を返す。
// 値を読む前に Value で確かめる手順を利用者に負わせず、ゼロ値は UnavailableReason と同じく止まる。
func (o SettingObservation[T]) HasUnknownValue() bool {
	if o.observed {
		return false
	}
	return o.UnavailableReason() == UnverifiableUnknownValue
}
