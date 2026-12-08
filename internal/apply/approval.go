package apply

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/invariant"
)

// ApprovalMethod は、利用者が選んだ承認方法。承認を求めなかった実行でも一つ定まる。
type ApprovalMethod int

const (
	ApprovalInteractive ApprovalMethod = iota + 1
	ApprovalAutomatic
)

// approvalMethods は、すべての ApprovalMethod。JSON Schema の列挙と食い違えばテストで検出するために使う。
var approvalMethods = []ApprovalMethod{ApprovalInteractive, ApprovalAutomatic}

// approvalRecord は、一回の設定変更の実行での承認の結果。
// 不成立は承認が得られない形と error を必ず伴うため、notApprovedRecord でだけ作る。
type approvalRecord struct {
	result approvalResult
	// reason は result が approvalNotApproved のときだけ持つ。
	reason NotApprovedReason
	// err は、更新を開始しなかったことを利用者に示す error。承認の成立と、変更不要で求めなかったときは nil。
	err error
}

// approvalResult は、承認の結果の区別。
type approvalResult int

const (
	approvalNotRequested approvalResult = iota + 1
	approvalApproved
	approvalNotApproved
)

// approvalResults は、すべての approvalResult。JSON Schema の列挙と食い違えばテストで検出するために使う。
var approvalResults = []approvalResult{approvalNotRequested, approvalApproved, approvalNotApproved}

// NotApprovedReason は、承認が得られない形。
type NotApprovedReason int

const (
	ApprovalDeclined NotApprovedReason = iota + 1
	ApprovalTerminalUnavailable
	ApprovalInterrupted
)

// notApprovedReasons は、すべての NotApprovedReason。JSON Schema の列挙と食い違えばテストで検出するために使う。
var notApprovedReasons = []NotApprovedReason{ApprovalDeclined, ApprovalTerminalUnavailable, ApprovalInterrupted}

// obtainApproval は、変更計画 p を cfg.PresentationOut に提示し、承認の対象があるときだけ cfg.Approve で承認を求めて、承認の結果と、承認が成立したときの承認された変更計画を返す。
// 提示の失敗は、承認の結果にせず error で返す。変更計画の書き込みの失敗は、承認プロンプトと通知の書き込みの失敗と同じ形の *PresentationError を包んだ error にする。
// 承認の手段が返す *NotApprovedError でない error は、包まずに返す。プロンプトと通知の書き込みの失敗は、承認の手段が *PresentationError で包むため。
// 承認の対象を導けなければ (適用不能な変更予定があれば)、利用者がすべての理由を読めるよう変更計画を表示し、承認を求めない。
// 変更計画を書けなかったときも、導けなかった理由を失わないよう、提示の失敗とあわせて返す。
// 承認の手段が nil を返しても、それまでに実行の中止を求められていれば、承認の成立 (execution.Approve) は成立させないため、中断による不成立にする。
func obtainApproval(ctx context.Context, cfg Config, p changeplan.Plan) (approvalRecord, execution.ApprovedChangePlan, error) {
	text := changeplandisplay.Text(cfg.Configuration.Path, p)
	repositories, err := p.ChangesToApprove()
	if err != nil {
		err = fmt.Errorf("%w; no changes made", err)
		if _, writeErr := io.WriteString(cfg.PresentationOut, text); writeErr != nil {
			return approvalRecord{}, execution.ApprovedChangePlan{}, errors.Join(changePlanWriteError(writeErr), err)
		}
		return notRequestedRecord(err), execution.ApprovedChangePlan{}, nil
	}
	if !slices.ContainsFunc(p.Repositories, changeplan.RepositoryPlan.HasPlannedChanges) {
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
			return notApprovedRecord(ApprovalInterrupted, ctx.Err()), execution.ApprovedChangePlan{}, nil
		}
		return approvalRecord{}, execution.ApprovedChangePlan{}, fmt.Errorf("apply cancelled: %w; no changes made", err)
	}
	return approvalRecord{result: approvalApproved}, approved, nil
}

// notRequestedRecord は、承認を求めなかった承認の結果を返す。err は、変更不要なら nil、適用不能なら更新を開始しなかったことを示す error。
func notRequestedRecord(err error) approvalRecord {
	return approvalRecord{result: approvalNotRequested, err: err}
}

// notApprovedRecord は、承認が得られない形 reason と、その詳細 cause を伴う不成立の承認の結果を返す。
func notApprovedRecord(reason NotApprovedReason, cause error) approvalRecord {
	switch reason {
	case ApprovalDeclined, ApprovalTerminalUnavailable, ApprovalInterrupted:
		return approvalRecord{result: approvalNotApproved, reason: reason, err: fmt.Errorf("apply cancelled: %w; no changes made", cause)}
	}
	return invariant.UnhandledCase[approvalRecord](reason)
}

// changePlanWriteError は、変更計画を書けなかった error err を、承認プロンプトと通知の書き込みの失敗と同じく、操作と更新を開始しなかったことを添えた提示の失敗にする。
func changePlanWriteError(err error) error {
	return fmt.Errorf("apply cancelled: %w; no changes made", &PresentationError{Err: fmt.Errorf("write change plan: %w", err)})
}
