package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

// cutProgressLog は、stderr を、先頭の進行ログの行と残りに分ける。repositories には、計画時の観測を始めた対象リポジトリの名前を並びのとおりに渡す。
// 進行ログの文言は外部契約でないため、行は位置と対象リポジトリの名前で見分ける。先頭の行が repositories と合わなければテストを止める。
func cutProgressLog(t *testing.T, stderr string, repositories ...string) (lines []string, rest string) {
	t.Helper()
	rest = stderr
	for _, repository := range repositories {
		line, after, ok := strings.Cut(rest, "\n")
		if !ok || !strings.Contains(line, repository) {
			t.Fatalf("got stderr %q, want it to start with one progress log line for each of %v", stderr, repositories)
		}
		lines, rest = append(lines, line), after
	}
	return lines, rest
}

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
