package plan

import (
	"errors"
	"io"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplanjson"
	"github.com/tmknom/reco/internal/jsonoutput"
)

// planResult は、plan の機械可読な結果。
type planResult struct {
	jsonoutput.ResultHeader
	Repositories []changeplanjson.RepositoryPlan `json:"repositories"`
}

// writeJSON は、変更計画 p を、JSON 表示仕様の plan の結果として w に書く。
// default の表示と違い、承認の対象を書き出しより先に導く。succeeded と書いたあとにエラー終了すると、status と終了コードの対応が崩れるため。
// 適用不能を理由に導けなければ、変更計画の全体を not_applicable として書いてから、その error を返す。書けなかったときも、適用不能の理由を失わないよう両方を返す。
// ほかの理由で導けなければ、status に当てる値がないため何も書かずに error を返す。
func writeJSON(w io.Writer, p changeplan.Plan) error {
	_, approveErr := p.ChangesToApprove()
	status := jsonoutput.StatusSucceeded
	switch {
	case errors.Is(approveErr, changeplan.ErrNotApplicable):
		status = jsonoutput.StatusNotApplicable
	case approveErr != nil:
		return approveErr
	}
	if err := jsonoutput.Write(w, planResult{ResultHeader: jsonoutput.NewResultHeader(status), Repositories: changeplanjson.RepositoryPlans(p)}); err != nil {
		return errors.Join(err, approveErr)
	}
	return approveErr
}
