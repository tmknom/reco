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
func environmentDeletionLossOf(environment observation.Environment) (*EnvironmentDeletionLoss, observation.UnavailableReason, []observation.UninterpretedPart) {
	variables, secrets := environment.Variables(), environment.Secrets()
	deleted := environment.DeletedValue()
	deletedValue, ok := deleted.Value()
	if !ok {
		return nil, deleted.UnavailableReason(), deleted.UninterpretedProtectionRules()
	}
	return &EnvironmentDeletionLoss{DeletedValue: deletedValue, Variables: variables.Existing, Secrets: secrets.Existing}, nil, nil
}

// unshowableDeletedValue は、変更予定 s が Environment の削除で、計画時に観測した Environment の削除で失われる値の全体を示せないとき、
// 適用不能の判断と真を返す。削除の変更予定でない計画と、失われる値を示せる削除では偽を返す。
// 示せるかと理由は reconcile が入れた削除で失われるもの (s.EnvironmentDeletionLoss) と示せない理由 (s.DeletedValueUnavailableReason) で決め、観測を引き直さない。
// 同じ観測から二度導いて判断を食い違わせないため。
// 理由が解釈しない部分なら解釈しなかったもの (s.UninterpretedParts) を伴う。失われる値の観測が作らない理由は、別の理由の文言で示さないよう止まる。
func unshowableDeletedValue(s reconciledSetting) (Applicability, bool) {
	if !isEnvironmentDeletion(s.Unit, s.Result, s.Desired) || s.EnvironmentDeletionLoss != nil {
		return Applicability{}, false
	}
	switch reason := s.DeletedValueUnavailableReason; reason {
	case observation.UnverifiableUninterpretedParts, observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned:
		return NotApplicableUnshowableDeletedValue(reason.(observation.UnverifiableReason), s.UninterpretedParts), true
	default:
		return invariant.Violated[Applicability]("changeplan: %s cannot show its deleted value for an unexpected reason %v", s.Unit.String(), reason), true
	}
}
