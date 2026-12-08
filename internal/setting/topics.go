package setting

import (
	"slices"
)

// TopicsNotIn は、Topics の名前 topics のうち others にない名前を、topics の並びで重複を除いて返す。
func TopicsNotIn(topics, others []string) []string {
	return elementsNotIn(topics, others, identity[string])
}

// topicSet は、Topics の順序と重複を値の違いにしないため (General の設計の設定と管理の単位)、引数を書き換えずに写しを整列して重複を除く。
func topicSet(topics []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(topics)))
}
