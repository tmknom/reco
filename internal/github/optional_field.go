package github

import (
	"encoding/json"
	"fmt"
)

// optionalBoolObservation は、公式の仕様が省略を許す真偽値 raw を観測結果にする。
func optionalBoolObservation(field string, raw json.RawMessage) (SettingObservation[bool], error) {
	value, returned, err := optionalValue[bool](field, raw)
	if err != nil {
		return SettingObservation[bool]{}, err
	}
	if !returned {
		return Unavailable[bool](UnavailableNotReturned), nil
	}
	return Observed(value), nil
}

// optionalEnumObservation は、公式の仕様が省略を許し、GitHub が値を足し得る列挙の文字列 raw を parse で読み、観測結果にする。
func optionalEnumObservation[T any](field string, raw json.RawMessage, parse func(string) (T, bool)) (SettingObservation[T], error) {
	value, returned, err := optionalValue[string](field, raw)
	if err != nil {
		return SettingObservation[T]{}, err
	}
	if !returned {
		return Unavailable[T](UnavailableNotReturned), nil
	}
	return enumObservation(value, parse), nil
}

// optionalValue は、公式の仕様が省略を許すフィールドの未解釈の値 raw を T として読む。欠落なら returned が偽になる。
// 欠落は観測不能にするが、null と T に合わない値は省略ではないため、取得契約に適合しない応答にする。
func optionalValue[T any](field string, raw json.RawMessage) (value T, returned bool, err error) {
	if raw == nil {
		return value, false, nil
	}
	var p *T
	if err := json.Unmarshal(raw, &p); err != nil {
		return value, false, fmt.Errorf("%w: %s: %w", ErrUnexpectedResponse, field, err)
	}
	if p == nil {
		return value, false, fmt.Errorf("%w: missing fields: %s", ErrUnexpectedResponse, field)
	}
	return *p, true, nil
}
