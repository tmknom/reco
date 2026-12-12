package setting

import "slices"

// parseEnumeration は、s が列挙の取り得る値 values のどれかに完全一致するときだけ、その値と真を返す。
// 受理する値を一覧から決めるのは、一覧と解析が受理する値を食い違わせないため。
func parseEnumeration[T ~string](s string, values []T) (T, bool) {
	if v := T(s); slices.Contains(values, v) {
		return v, true
	}
	return "", false
}
