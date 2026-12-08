package changeplan

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// variableOperationOf は、Variable の変更予定 s の更新操作を、承認時に予定した変数の値 anticipated を基準にして返す。
// 期待値が存在しないことなら削除で、存在しないことを送る。期待値が値なら、anticipated が存在しないことなら作成、値なら値の変更で、期待値を送る。
// 更新エンドポイントは、宛先の違う Repository Variable と Environment Variable を変数の形で分ける。
// 基準が観測不能なら値がゼロ値になり、Equal で止まる。どの更新エンドポイントかを決められないため。
// 存在しない変数への削除も、照合が一致にして変更予定を作らないため止まる。
func variableOperationOf(s SettingPlan, anticipated AnticipatedValue) UpdateOperation {
	value, _ := anticipated.Value()
	bases := []PreconditionBasis{{Unit: s.Unit, AnticipatedValue: anticipated}}
	if s.Desired.Equal(setting.Absent()) {
		if value.Equal(setting.Absent()) {
			return invariant.Violated[UpdateOperation]("changeplan: deletion of %s is planned while it is absent", s.Unit.String())
		}
		return UpdateOperation{Endpoint: settingdef.VariableDeletionEndpoint(s.Unit), SentValues: []settingdef.SentValue{settingdef.SendValue(s.Unit, setting.Absent())}, PreconditionBases: bases}
	}
	endpoint := settingdef.VariableValueUpdateEndpoint(s.Unit)
	if value.Equal(setting.Absent()) {
		endpoint = settingdef.VariableCreationEndpoint(s.Unit)
	}
	return UpdateOperation{Endpoint: endpoint, SentValues: []settingdef.SentValue{settingdef.SendValue(s.Unit, s.Desired)}, PreconditionBases: bases}
}
