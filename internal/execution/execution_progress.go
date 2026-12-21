package execution

import (
	"time"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// progressReceiver は、進行の知らせ (変更の実行の設計) を受け取る側。
type progressReceiver interface {
	ChangeStarting(target repository.Reference, units []setting.Unit)
	WaitingToConfirmDesiredState(target repository.Reference, units []setting.Unit, delay time.Duration, nextAttempt, limit int)
	WaitingForPrecedingUpdate(target repository.Reference, units []setting.Unit, delay time.Duration, nextAttempt, limit int)
}

// executionProgress は、進行の知らせを受け取る側に渡す。
// ゼロ値は何も渡さない。受け取る側を渡さない実行が、進行の知らせのための分岐なしに同じ経路を通るため。
type executionProgress struct {
	receiver progressReceiver
}

// changeStarting は、対象リポジトリ target の論理的な設定変更 change の実行に入ることを渡す。
func (p executionProgress) changeStarting(target repository.Reference, change changeplan.LogicalChange) {
	if p.receiver == nil {
		return
	}
	p.receiver.ChangeStarting(target, change.Units())
}

// waitingToConfirmDesiredState は、change の更新後の観測し直しの前に delay だけ待つことを渡す。
// nextAttempt は待ったあとの観測が何回目か (1始まり)、limit は観測の回数の上限。
func (p executionProgress) waitingToConfirmDesiredState(target repository.Reference, change changeplan.LogicalChange, delay time.Duration, nextAttempt, limit int) {
	if p.receiver == nil {
		return
	}
	p.receiver.WaitingToConfirmDesiredState(target, change.Units(), delay, nextAttempt, limit)
}

// waitingForPrecedingUpdate は、change の後続の更新操作の直前の観測し直しの前に delay だけ待つことを渡す。
// nextAttempt と limit は waitingToConfirmDesiredState と同じ。
func (p executionProgress) waitingForPrecedingUpdate(target repository.Reference, change changeplan.LogicalChange, delay time.Duration, nextAttempt, limit int) {
	if p.receiver == nil {
		return
	}
	p.receiver.WaitingForPrecedingUpdate(target, change.Units(), delay, nextAttempt, limit)
}
