package setting

import (
	"slices"
	"strconv"
	"strings"
)

// TopicsNotIn は、Topics の名前 topics のうち others にない名前を、topics の並びで重複を除いて返す。
func TopicsNotIn(topics, others []string) []string {
	return elementsNotIn(topics, others, identity[string])
}

// topicSet は、Topics の順序と重複を値の違いにしないため (General の設計の設定と管理の単位)、引数を書き換えずに写しを整列して重複を除く。
func topicSet(topics []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(topics)))
}

// topicsString は、Topics の名前を保った並びのまま1行で表す。
// 観測した名前は GitHub が返した reco の検証していない文字列のため、quote で改行や制御文字が変更計画の行を偽装しないようにする。
func topicsString(topics []string) string {
	quoted := make([]string, len(topics))
	for i, topic := range topics {
		quoted[i] = strconv.Quote(topic)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
