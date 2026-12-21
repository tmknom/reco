package execution

import (
	"time"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// progressRecorder が記録する、進行の知らせの種類。
const (
	changeStartingNotice               = "change starting"
	waitingToConfirmDesiredStateNotice = "waiting to confirm desired state"
	waitingForPrecedingUpdateNotice    = "waiting for preceding update"
)

// progressNotice は、progressRecorder が受けた進行の知らせの一つ。開始の知らせは、待つ時間と回数を持たない。
type progressNotice struct {
	kind        string
	target      repository.Reference
	units       []setting.Unit
	delay       time.Duration
	nextAttempt int
	limit       int
}

// progressRecorder は、受けた進行の知らせを順に記録する。
// onNotice があれば、知らせを受けるたびに記録より前に呼ぶ。知らせの時点の要求と待機の数を、テストが読むために使う。
type progressRecorder struct {
	notices  []progressNotice
	onNotice func()
}

func (r *progressRecorder) ChangeStarting(target repository.Reference, units []setting.Unit) {
	r.record(progressNotice{kind: changeStartingNotice, target: target, units: units})
}

func (r *progressRecorder) WaitingToConfirmDesiredState(target repository.Reference, units []setting.Unit, delay time.Duration, nextAttempt, limit int) {
	r.record(progressNotice{kind: waitingToConfirmDesiredStateNotice, target: target, units: units, delay: delay, nextAttempt: nextAttempt, limit: limit})
}

func (r *progressRecorder) WaitingForPrecedingUpdate(target repository.Reference, units []setting.Unit, delay time.Duration, nextAttempt, limit int) {
	r.record(progressNotice{kind: waitingForPrecedingUpdateNotice, target: target, units: units, delay: delay, nextAttempt: nextAttempt, limit: limit})
}

func (r *progressRecorder) record(notice progressNotice) {
	if r.onNotice != nil {
		r.onNotice()
	}
	r.notices = append(r.notices, notice)
}
