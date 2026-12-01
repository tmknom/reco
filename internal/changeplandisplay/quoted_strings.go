package changeplandisplay

import (
	"strconv"
	"strings"
)

// quotedStringsText は、GitHub が返し得る任意の文字列の一覧 (パターン、Environment の名前など) を、二重引用符で囲んでエスケープした要素の並びで返す。
// 要素の改行や制御文字が変更計画の行を偽装しないようにするため。
func quotedStringsText(texts []string) string {
	quoted := make([]string, len(texts))
	for i, t := range texts {
		quoted[i] = strconv.Quote(t)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
