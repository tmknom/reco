package jsonoutput

import (
	"bytes"
	"encoding/json"
	"io"
)

// ResultHeader は、機械可読な結果のトップレベルに必ずある、版とコマンドの終わり方。
// 使う側は結果の型に埋め込み、フィールドを同じ階層に並べる。
type ResultHeader struct {
	FormatVersion string `json:"format_version"`
	Status        Status `json:"status"`
}

// Status は、コマンドの終わり方。閉じた列挙で、値の一覧が JSON の契約である。
type Status string

const (
	StatusSucceeded     Status = "succeeded"
	StatusNotApplicable Status = "not_applicable"
	StatusNotApproved   Status = "not_approved"
	StatusNotCompleted  Status = "not_completed"
	StatusErrored       Status = "errored"
)

// formatVersion は、JSON の外部契約の版。reco のリリースバージョンとは独立に、非互換の変更で上げる。
const formatVersion = "v1alpha1"

// Statuses は、すべての Status を返す。JSON Schema の列挙と食い違えばテストで検出するために使う。
func Statuses() []Status {
	return []Status{StatusSucceeded, StatusNotApplicable, StatusNotApproved, StatusNotCompleted, StatusErrored}
}

// NewResultHeader は、終わり方 status の、いまの版の ResultHeader を返す。
func NewResultHeader(status Status) ResultHeader {
	return ResultHeader{FormatVersion: formatVersion, Status: status}
}

// Write は、result を一つの JSON オブジェクトと改行一つにし、全体を組み立ててから w に一度だけ書く。
// 組み立ての途中で失敗したときに、不完全な JSON を書き始めないため。
// json.Marshal を使わないのは、HTML 向けのエスケープ (< を < にするなど) を止められないため。
func Write(w io.Writer, result any) error {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}
