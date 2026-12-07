package github

import (
	"encoding/json"
	"fmt"

	"github.com/tmknom/reco/internal/observation"
)

// optionalBoolObservation は、公式の仕様が省略を許す真偽値 raw を観測結果にする。
func optionalBoolObservation(field string, raw json.RawMessage) (observation.SettingObservation[bool], error) {
	value, returned, err := optionalValue[bool](field, raw)
	if err != nil {
		return observation.SettingObservation[bool]{}, err
	}
	return observation.OfOptional(value, returned), nil
}

// optionalEnumObservation は、公式の仕様が省略を許し、GitHub が値を足し得る列挙の文字列 raw を parse で読み、観測結果にする。
func optionalEnumObservation[T any](field string, raw json.RawMessage, parse func(string) (T, bool)) (observation.SettingObservation[T], error) {
	value, returned, err := optionalValue[string](field, raw)
	if err != nil {
		return observation.SettingObservation[T]{}, err
	}
	return observation.OfOptionalEnum(value, returned, parse), nil
}

// optionalValue は、公式の仕様が省略を許すフィールドの未解釈の値 raw を T として読む。欠落なら returned が偽になる。
// 欠落は観測不能にするが、null と T に合わない値は省略ではないため、取得契約に適合しない応答にする。
func optionalValue[T any](field string, raw json.RawMessage) (value T, returned bool, err error) {
	if raw == nil {
		return value, false, nil
	}
	var p *T
	if err := json.Unmarshal(raw, &p); err != nil {
		return value, false, fmt.Errorf("%w: %s: %w", observation.ErrUnexpectedResponse, field, err)
	}
	if p == nil {
		return value, false, missingOrNullError(nil, []string{field})
	}
	return *p, true, nil
}
