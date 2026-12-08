package changeplanview

import (
	"io"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/present/jsonresult"
)

// planResult は、plan の機械可読な結果。
type planResult struct {
	jsonresult.ResultHeader
	Repositories []RepositoryPlan `json:"repositories"`
}

// WritePlanJSON は、変更計画 p を、JSON 表示仕様の plan の結果として w に書く。
// 適用不能な変更予定があれば、変更計画の全体を not_applicable として書く。
// status は、承認の対象を導けないこと (ErrNotApplicable) と同じ条件から導き、終了コードと食い違わないようにする。
func WritePlanJSON(w io.Writer, p changeplan.Plan) error {
	status := jsonresult.StatusSucceeded
	if p.HasNotApplicableChanges() {
		status = jsonresult.StatusNotApplicable
	}
	return jsonresult.Write(w, planResult{ResultHeader: jsonresult.NewResultHeader(status), Repositories: RepositoryPlans(p)})
}
