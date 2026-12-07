package changeplan

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// EnvironmentDeletionLoss は、Environment の削除の変更予定が承認の前に示し、変更前提で計画時のままかを確かめるもの。
// 削除で失われる値と、変更に伴う副作用として一緒に消える Environment Variable と Environment Secret の一覧からなる。
// 計画 (SettingPlan.EnvironmentDeletionLoss) と変更前提の基準 (PreconditionBasis.AnticipatedEnvironmentDeletionLoss) が同じポインタを持ち、
// 示した内容と比べる内容を同じ値から読む。
type EnvironmentDeletionLoss struct {
	DeletedValue setting.EnvironmentDeletedValue
	// Variables は、一緒に消える Environment Variable を、計画時に観測した並びで持つ。
	Variables []observation.Variable
	// Secrets は、一緒に消える Environment Secret を、計画時に観測した並びで持つ。
	Secrets []observation.EnvironmentSecret
}

// SideEffectEnvironmentDeletionLoss は、一覧を持たない副作用の種類を示す計画 s から、一覧を読む削除で失われるものを返す。
// 持たない計画の副作用は、一覧を示せないため止まる。
func (s SettingPlan) SideEffectEnvironmentDeletionLoss() EnvironmentDeletionLoss {
	if s.EnvironmentDeletionLoss == nil {
		return invariant.Violated[EnvironmentDeletionLoss]("changeplan: %s has an environment side effect without the environment deletion loss", s.Unit.String())
	}
	return *s.EnvironmentDeletionLoss
}

// environmentDeletionLossOf は、存在しないことを宣言した Environment そのものの管理の単位 unit について、計画時に存在を観測した environment から、
// 削除で失われる値の全体を読めたときだけ、削除で失われるものを返す。読めなければ nil と、示せない理由と、その理由が知らない種類の保護ルールならその保護ルールを返す。
// 示せない Environment の削除は適用不能で、承認の対象にならないため (judge)。理由と保護ルールは、適用不能の理由を決めるのに使う (unshowableDeletedValue)。
// 変数か Secret の一覧を読んでいなければ、失われる値を示せるかによらず止まる。読んでいない一覧を空として示すと、一緒に消えるものを示さずに承認を求めるため。
func environmentDeletionLossOf(unit setting.Unit, environment observation.Environment) (*EnvironmentDeletionLoss, observation.UnavailableReason, []observation.UninterpretedPart) {
	if environment.Variables == nil || environment.Secrets == nil {
		return invariant.Violated[*EnvironmentDeletionLoss]("changeplan: %s is declared absent without its variables and secrets read", unit.String()), nil, nil
	}
	deleted := environment.DeletedValue()
	deletedValue, ok := deleted.Value()
	if !ok {
		return nil, deleted.UnavailableReason(), deleted.UninterpretedProtectionRules()
	}
	return &EnvironmentDeletionLoss{DeletedValue: deletedValue, Variables: environment.Variables.Existing, Secrets: environment.Secrets.Existing}, nil, nil
}
