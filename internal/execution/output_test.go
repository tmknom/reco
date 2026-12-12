package execution

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

// newDebugLogger は、out に debug の JSON で書くロガーを作る。
func newDebugLogger(out *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// decodeLogLines は、JSON のログを 1 行 1 record の map に復号する。
func decodeLogLines(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}
