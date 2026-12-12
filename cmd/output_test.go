package cmd

import (
	"encoding/json"
	"strings"
)

// splitDebugRecords は、stderr を、DEBUG のレコードと、それ以外の行に分ける。それ以外の行は、並びと改行を変えずにつなぐ。
// JSON でない行 (人が読む変更計画、承認の通知) もそれ以外の行に残す。
func splitDebugRecords(stderr string) (debug []map[string]any, rest string) {
	var b strings.Builder
	for line := range strings.SplitAfterSeq(stderr, "\n") {
		var record map[string]any
		if json.Unmarshal([]byte(line), &record) == nil && record["level"] == "DEBUG" {
			debug = append(debug, record)
			continue
		}
		b.WriteString(line)
	}
	return debug, b.String()
}
