package observationview

import (
	"encoding/json"
	"testing"
)

// jsonValue は、v を JSON にして読み直した値を返す。受け手が読むのは Go の値ではなく JSON のため、比較と検証は JSON の値で行う。
func jsonValue(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal(%#v): %v", v, err)
	}
	return decodeJSON(t, string(data))
}

func decodeJSON(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("json.Unmarshal(%s): %v", s, err)
	}
	return v
}
