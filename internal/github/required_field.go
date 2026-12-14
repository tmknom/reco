package github

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
)

const unsupportedValueNextStep = "this is unlikely to be caused by insufficient permissions; if it persists, report it at " + invariant.BugReportURL

type requiredField struct {
	key  string
	read bool
}

// decodePayload は応答のオブジェクト data を、型を確かめる T と、キーと値の組の両方に読む。
// T のポインタのフィールドでは欠落と null がどちらも nil になるため、どちらかをキーと値の組で見分ける。
func decodePayload[T any](data []byte) (T, map[string]json.RawMessage, error) {
	var payload T
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return payload, nil, err
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return payload, nil, err
	}
	return payload, fields, nil
}

func required[T any](key string, value *T) requiredField {
	return requiredField{key: key, read: value != nil}
}

// requireFields は、値を読めなかった取得契約が求める項目を、オブジェクト fields のキーで欠落と null（null のオブジェクトを含む）に分け、prefix を前置した経路で error にする。
// 読めたかを fields で決めないのは、encoding/json が大文字と小文字だけが違うキーもフィールドに読み、後のキーが勝つためで、fields のキーに値があっても読めないことがある。
func requireFields(fields map[string]json.RawMessage, prefix string, items ...requiredField) error {
	var missing, null []string
	for _, item := range items {
		if item.read {
			continue
		}
		if _, returned := fields[item.key]; returned || fields == nil {
			null = append(null, prefix+item.key)
		} else {
			missing = append(missing, prefix+item.key)
		}
	}
	return missingOrNullError(missing, null)
}

// requireKeys は、値をオブジェクト fields から読む関数のために、fields が取得契約が求める項目 keys を値とともに返したかを確かめる。
func requireKeys(fields map[string]json.RawMessage, prefix string, keys ...string) error {
	items := make([]requiredField, len(keys))
	for i, key := range keys {
		items[i] = requiredField{key: key, read: !isAbsent(fields[key])}
	}
	return requireFields(fields, prefix, items...)
}

// decodeRequired は、取得契約が求める項目 raw を T として読む。欠落と null は、既定値で補わず契約外の応答とする。
func decodeRequired[T any](raw json.RawMessage, path string) (T, error) {
	var v T
	switch {
	case raw == nil:
		return v, missingOrNullError([]string{path}, nil)
	case string(raw) == "null":
		return v, missingOrNullError(nil, []string{path})
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("%w: %s: %w", observation.ErrUnexpectedResponse, path, err)
	}
	return v, nil
}

// missingOrNullError は、欠けた項目 missing と null の項目 null を報告する取得契約に適合しない応答の error を返す。どちらもなければ nil を返す。
// 文言を分ける理由と添える次にすることは GitHub API 通信の設計の取得契約にある。欠落を先に並べるのは、利用者が直せる権限の不足を先に示すため。
func missingOrNullError(missing, null []string) error {
	var reasons []string
	nextStep := unsupportedValueNextStep
	if len(missing) > 0 {
		reasons = append(reasons, "missing fields: "+strings.Join(missing, ", "))
		nextStep = permissionNextStep
	}
	if len(null) > 0 {
		reasons = append(reasons, "unsupported value: "+strings.Join(null, ", "))
	}
	if len(reasons) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s: %s", observation.ErrUnexpectedResponse, strings.Join(reasons, "; "), nextStep)
}

// unsupportedValueError は、reco が受け付けない値を返した項目 path の、取得契約に適合しない応答の error を返す。
func unsupportedValueError(path string) error {
	return missingOrNullError(nil, []string{path})
}

// isAbsent は、キーの欠落か null の値かを返す。欠落した値は nil、null の値は "null" の RawMessage になる。
func isAbsent(raw json.RawMessage) bool {
	return raw == nil || string(raw) == "null"
}
