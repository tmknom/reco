// Package progressview は、進行ログの文言を持ち、出来事ごとに1行を書く。
package progressview

import (
	"fmt"
	"io"

	"github.com/tmknom/reco/internal/repository"
)

// Writer は進行ログの書き手。ゼロ値は何も書かない。
type Writer struct {
	out io.Writer
}

// New は、out に進行ログを書く Writer を返す。
func New(out io.Writer) Writer {
	return Writer{out: out}
}

// ObservationStarting は、選択した total 件のうち position 番目の対象リポジトリ target の、計画時の観測の開始を書く。
func (w Writer) ObservationStarting(target repository.Reference, position, total int) {
	w.write(fmt.Sprintf("Reading %s (%d of %d)...", target, position, total))
}

func (w Writer) write(line string) {
	if w.out == nil {
		return
	}
	// 進行ログは結果にも承認にも要る情報を持たないため、書けなくても処理を変えない
	_, _ = io.WriteString(w.out, line+"\n")
}
