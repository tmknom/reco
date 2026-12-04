package apply

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/invariant"
)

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

// NotApprovedReason は、承認が得られない形。
type NotApprovedReason int

const (
	ApprovalDeclined NotApprovedReason = iota + 1
	ApprovalTerminalUnavailable
	ApprovalInterrupted
)

// obtainApproval は、変更計画 p を提示し、承認の対象があるときだけ cfg.Approve で承認を求めて、承認の結果と承認の対象を返す。
// 提示の失敗と、承認の対象を導けない不具合は、承認の結果にせず error で返す。
// 承認の対象を導けなければ (適用不能な変更予定があれば)、利用者がすべての理由を読めるよう変更計画を表示し、承認を求めない。
// 承認の手段が nil を返しても、それまでに実行の中止を求められていれば、承認が成立する前の中断として不成立にする。
func obtainApproval(ctx context.Context, cfg Config, p changeplan.Plan) (approvalRecord, []changeplan.RepositoryChanges, error) {
	text := changeplandisplay.Text(cfg.Configuration.Path, p)
	repositories, err := p.ChangesToApprove()
	if err != nil {
		if _, writeErr := io.WriteString(cfg.Out, text); writeErr != nil {
			return approvalRecord{}, nil, writeErr
		}
		err = fmt.Errorf("%w; no changes made", err)
		if !errors.Is(err, changeplan.ErrNotApplicable) {
			return approvalRecord{}, nil, err
		}
		return notRequestedRecord(err), nil, nil
	}
	if !slices.ContainsFunc(p.Repositories, changeplan.RepositoryPlan.HasPlannedChanges) {
		if _, err := io.WriteString(cfg.Out, text); err != nil {
			return approvalRecord{}, nil, err
		}
		return notRequestedRecord(nil), nil, nil
	}
	if _, err := io.WriteString(cfg.Out, text+"\n"); err != nil {
		return approvalRecord{}, nil, err
	}
	if err := cfg.Approve(ctx); err != nil {
		var notApproved *NotApprovedError
		if !errors.As(err, &notApproved) {
			return approvalRecord{}, nil, fmt.Errorf("apply cancelled: %w; no changes made", err)
		}
		return notApprovedRecord(notApproved.Reason, err), nil, nil
	}
	if err := ctx.Err(); err != nil {
		return notApprovedRecord(ApprovalInterrupted, err), nil, nil
	}
	return approvalRecord{result: approvalApproved}, repositories, nil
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
