// Package progressview は、進行ログの文言を持ち、知らせごとに1行を書く。
package progressview

import (
	"fmt"
	"io"
	"time"

	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Writer は進行ログの書き手。ゼロ値は何も書かない。
type Writer struct {
	out io.Writer
}

// New は、out に進行ログを書く Writer を返す。
func New(out io.Writer) Writer {
	return Writer{out: out}
}

// PlanObservationStarting は、選択した total 件のうち position 番目の対象リポジトリ target の、計画時の観測の開始を書く。
func (w Writer) PlanObservationStarting(target repository.Reference, position, total int) {
	w.write(fmt.Sprintf("Reading %s (%d of %d)...", target, position, total))
}

// ChangeStarting は、対象リポジトリ target の、管理の単位 units をまとめた論理的な設定変更の開始を書く。
func (w Writer) ChangeStarting(target repository.Reference, units []setting.Unit) {
	w.write(fmt.Sprintf("%s: applying %s...", target, changeplanview.LogicalChangeLabel(units)))
}

// WaitingToConfirmDesiredState は、更新後の観測し直しの前の待機を書く。
// delay は待つ時間、nextAttempt は待ったあとの観測が何回目か、limit は観測の回数の上限。
func (w Writer) WaitingToConfirmDesiredState(target repository.Reference, units []setting.Unit, delay time.Duration, nextAttempt, limit int) {
	w.waiting(target, units, "desired state not confirmed yet", delay, nextAttempt, limit)
}

// WaitingForPrecedingUpdate は、後続の更新操作の直前の観測し直しの前の待機を書く。引数は WaitingToConfirmDesiredState と同じ。
func (w Writer) WaitingForPrecedingUpdate(target repository.Reference, units []setting.Unit, delay time.Duration, nextAttempt, limit int) {
	w.waiting(target, units, "preceding update not visible yet", delay, nextAttempt, limit)
}

// waiting は、観測した事実 observed に続けて、待つ秒数と回数を書く。
// 待つ時間は秒の数で書く。time.Duration の既定の書式は、1分を超えると 2m8s のように単位を混ぜるため。
func (w Writer) waiting(target repository.Reference, units []setting.Unit, observed string, delay time.Duration, nextAttempt, limit int) {
	w.write(fmt.Sprintf("%s: %s: %s; reading again in %ds (attempt %d of %d)", target, changeplanview.LogicalChangeLabel(units), observed, delay/time.Second, nextAttempt, limit))
}

func (w Writer) write(line string) {
	if w.out == nil {
		return
	}
	// 進行ログは結果にも承認にも要る情報を持たないため、書けなくても処理を変えない
	_, _ = io.WriteString(w.out, line+"\n")
}
