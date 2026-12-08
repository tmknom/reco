package plan

import (
	"errors"
	"io"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/present/changeplanview"
)

// writeJSON は、変更計画 p を、JSON 表示仕様の plan の結果として w に書く。
// default の表示と違い、承認の対象を書き出しより先に導く。succeeded と書いたあとにエラー終了すると、status と終了コードの対応が崩れるため。
// 適用不能を理由に導けなければ、変更計画の全体を書いてから、その error を返す。書けなかったときも、適用不能の理由を失わないよう両方を返す。
func writeJSON(w io.Writer, p changeplan.Plan) error {
	_, approveErr := p.ChangesToApprove()
	if err := changeplanview.WritePlanJSON(w, p); err != nil {
		return errors.Join(err, approveErr)
	}
	return approveErr
}
