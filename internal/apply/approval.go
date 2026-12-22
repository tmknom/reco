package apply

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/present/changeplanview"
)

// approvalRecord は、一回の設定変更の実行での承認の結果。
// 不成立は承認が得られない形と error を必ず伴うため、notApprovedRecord でだけ作る。
type approvalRecord struct {
	result approval.Result
	// reason は result が approval.NotApproved のときだけ持つ。
	reason approval.NotApprovedReason
	// err は、更新を開始しなかったことを利用者に示す error。承認の成立と、変更不要で求めなかったときは nil。
	err error
}

// obtainApproval は、変更計画 p を cfg.PresentationOut に提示し、承認の対象があるときだけ cfg.Approve で承認を求めて、承認の結果と、承認が成立したときの承認された変更計画を返す。
// 提示の失敗は、承認の結果にせず error で返す。変更計画の書き込みの失敗は、承認プロンプトと通知の書き込みの失敗と同じ形の *PresentationError を包んだ error にする。
// 承認の手段が返す *NotApprovedError でない error は、包まずに返す。プロンプトと通知の書き込みの失敗は、承認の手段が *PresentationError で包むため。
// 承認の対象を導けなければ (適用不能な変更予定があれば)、利用者がすべての理由を読めるよう変更計画を表示し、承認を求めない。
// 変更計画を書けなかったときも、導けなかった理由を失わないよう、提示の失敗とあわせて返す。
// 承認の手段が nil を返しても、それまでに実行の中止を求められていれば、承認の成立 (execution.Approve) は成立させないため、中断による不成立にする。
func obtainApproval(ctx context.Context, cfg Config, p changeplan.Plan) (approvalRecord, execution.ApprovedChangePlan, error) {
	text := changeplanview.Text(cfg.Configuration.Path, p)
	repositories, err := p.ChangesToApprove()
	if err != nil {
		// 適用不能の設定が ; で区切って並ぶため、末尾に置くと設定の一つに読める。利用者が取り消したのではないため、cancelledError を使わない
		err = fmt.Errorf("no changes made: %w", err)
		if _, writeErr := io.WriteString(cfg.PresentationOut, text); writeErr != nil {
			return approvalRecord{}, execution.ApprovedChangePlan{}, errors.Join(changePlanWriteError(writeErr), err)
		}
		return notRequestedRecord(err), execution.ApprovedChangePlan{}, nil
	}
	if !p.HasPlannedChanges() {
		if _, err := io.WriteString(cfg.PresentationOut, text); err != nil {
			return approvalRecord{}, execution.ApprovedChangePlan{}, changePlanWriteError(err)
		}
		return notRequestedRecord(nil), execution.ApprovedChangePlan{}, nil
	}
	if _, err := io.WriteString(cfg.PresentationOut, text+"\n"); err != nil {
		return approvalRecord{}, execution.ApprovedChangePlan{}, changePlanWriteError(err)
	}
	approved, err := execution.Approve(ctx, repositories, cfg.Approve)
	if err != nil {
		if notApproved, ok := errors.AsType[*NotApprovedError](err); ok {
			return notApprovedRecord(notApproved.Reason, err), execution.ApprovedChangePlan{}, nil
		}
		if errors.Is(err, execution.ErrInterruptedBeforeApproval) {
			return notApprovedRecord(approval.Interrupted, ctx.Err()), execution.ApprovedChangePlan{}, nil
		}
		return approvalRecord{}, execution.ApprovedChangePlan{}, cancelledError(err)
	}
	return approvalRecord{result: approval.Approved}, approved, nil
}

// notRequestedRecord は、承認を求めなかった承認の結果を返す。err は、変更不要なら nil、適用不能なら更新を開始しなかったことを示す error。
func notRequestedRecord(err error) approvalRecord {
	return approvalRecord{result: approval.NotRequested, err: err}
}

// notApprovedRecord は、承認が得られない形 reason と、その詳細 cause を伴う不成立の承認の結果を返す。
func notApprovedRecord(reason approval.NotApprovedReason, cause error) approvalRecord {
	switch reason {
	case approval.Declined, approval.TerminalUnavailable, approval.Interrupted:
		return approvalRecord{result: approval.NotApproved, reason: reason, err: cancelledError(cause)}
	}
	return invariant.UnhandledCase[approvalRecord](reason)
}

// changePlanWriteError は、変更計画を書けなかった error err を、承認プロンプトと通知の書き込みの失敗と同じく、操作と更新を開始しなかったことを添えた提示の失敗にする。
func changePlanWriteError(err error) error {
	return cancelledError(&PresentationError{Err: fmt.Errorf("write change plan: %w", err)})
}

// cancelledError は、更新を開始せずに止めたことを、原因 cause の前に示す error にする。
// 原因を末尾に置くのは、原因が次にすることを含むとき、それをエラーの末尾に残すため。
func cancelledError(cause error) error {
	return fmt.Errorf("apply cancelled, no changes made: %w", cause)
}
