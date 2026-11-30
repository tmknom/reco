package setting

// elementsNotIn は、elements のうち、key が others のどれとも同じにならない要素を、elements の並びで key の重複を除いて返す。
// 観測値の要素数は reco が制御しないため、map で引いて要素数の2乗の時間をかけない。
func elementsNotIn[T any, K comparable](elements, others []T, key func(T) K) []T {
	seen := make(map[K]struct{}, len(others))
	for _, e := range others {
		seen[key(e)] = struct{}{}
	}
	var missing []T
	for _, e := range elements {
		k := key(e)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		missing = append(missing, e)
	}
	return missing
}

// identity は、比較演算子で比べられる要素を、そのままキーにする。
func identity[T comparable](e T) T {
	return e
}
