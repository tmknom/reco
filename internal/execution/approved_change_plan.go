package execution

import (
	"context"
	"fmt"

	"github.com/tmknom/reco/internal/changeplan"
)

// ApprovedChangePlan は承認された変更計画で、承認が成立したときだけ作られる、変更の実行の唯一の入力。
// 承認した論理的な設定変更の並びを、対象リポジトリの宣言順に持つ。承認方法は持たない。理由はドメインモデルの承認と変更前提が定める。
// フィールドを公開しないのは、承認の成立 (Approve) を経ずに作らせないため (INV-003)。
type ApprovedChangePlan struct {
	repositories []changeplan.RepositoryChanges
}

// Approve は承認の成立で、承認の対象 repositories について承認の手段 approve で承認を求め、承認が成立したときだけ承認された変更計画を返す。
// repositories は、提示した変更計画から導いた承認の対象である。
// 承認の手段が承認を得られなかったことを返したら、その error をそのまま返す。承認が得られない形の区別は承認を求める側が持つため。
// 承認の手段が成立を返しても、それまでに実行の中止を求められていれば、承認が成立する前の中断として ErrInterruptedBeforeApproval を包んで返す。
func Approve(ctx context.Context, repositories []changeplan.RepositoryChanges, approve func(context.Context) error) (ApprovedChangePlan, error) {
	if err := approve(ctx); err != nil {
		return ApprovedChangePlan{}, err
	}
	if err := ctx.Err(); err != nil {
		return ApprovedChangePlan{}, fmt.Errorf("%w: %w", ErrInterruptedBeforeApproval, err)
	}
	return ApprovedChangePlan{repositories: repositories}, nil
}
