package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

// cutProgressLog は、stderr を、先頭の進行ログの行と残りに分ける。marks には、行ごとに、その行が示す名前を並びのとおりに渡す。
// 計画時の観測の開始の行は対象リポジトリの名前を、承認のあとの行は対象リポジトリの名前か管理設定の名前を渡す。
// 進行ログの文言は外部契約でないため、行は位置と、行が示す名前で見分ける。先頭の行が marks と合わなければテストを止める。
func cutProgressLog(t *testing.T, stderr string, marks ...string) (lines []string, rest string) {
	t.Helper()
	rest = stderr
	for _, mark := range marks {
		line, after, ok := strings.Cut(rest, "\n")
		if !ok || !strings.Contains(line, mark) {
			t.Fatalf("got stderr %q, want it to start with one progress log line for each of %v", stderr, marks)
		}
		lines, rest = append(lines, line), after
	}
	return lines, rest
}

// errorTexts は、エラーの1行だけが並ぶ stderr から、それぞれの "Error: " に続く部分を並びのまま返す。
// "Error: " で始まらない行 (進行ログ、診断ログ、cobra の使い方など) か、改行で終わらない行があればテストを止める。
func errorTexts(t *testing.T, stderr string) []string {
	t.Helper()
	var texts []string
	for line := range strings.Lines(stderr) {
		text, prefixed := strings.CutPrefix(line, "Error: ")
		text, terminated := strings.CutSuffix(text, "\n")
		if !prefixed || !terminated {
			t.Fatalf("got line %q in stderr %q, want only error lines", line, stderr)
		}
		texts = append(texts, text)
	}
	return texts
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
