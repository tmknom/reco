package github

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// UpdateDestination は、更新要求の宛先を決める材料のうち、更新エンドポイントからは決まらず、観測と承認時の予定から決まるもの。
// ゼロ値は材料を持たない。材料の要る更新エンドポイントへ材料なしで送ろうとすると、要求を送る前に止まる。
type UpdateDestination struct {
	environments    observation.Environments
	hasEnvironments bool
	rulesetID       observation.RulesetID
	hasRulesetID    bool
}

// InEnvironments は、d に、更新直前に観測した Environment の一覧 environments を足した宛先の材料を返す。
// Environment の綴りと、取り除く個別パターンの ID をこの一覧から引く。
func (d UpdateDestination) InEnvironments(environments observation.Environments) UpdateDestination {
	d.environments, d.hasEnvironments = environments, true
	return d
}

// WithRulesetID は、d に、承認時に予定した Ruleset の ID id を足した宛先の材料を返す。
func (d UpdateDestination) WithRulesetID(id observation.RulesetID) UpdateDestination {
	d.rulesetID, d.hasRulesetID = id, true
	return d
}

// environment は、宣言の名前 name の Environment への更新要求の宛先を、観測した一覧から引く。
func (d UpdateDestination) environment(name setting.EnvironmentName) environmentDestination {
	return environmentDestinationOf(d.readEnvironments(name), name)
}

// deploymentPatternID は、名前 name の Environment から取り除く個別パターン pattern の ID を、観測した一覧から引く。
// 取り方はドメインモデルの一覧の全体を宣言する設定との違いに従う。
// 変更前提が成立した観測は、基準のデプロイ元制限が取り除く要素を含むため必ずその要素を持ち、なければ止まる。宛先を決め直して別の要素へ送らないため。
func (d UpdateDestination) deploymentPatternID(name setting.EnvironmentName, pattern setting.DeploymentPattern) observation.DeploymentPatternID {
	existing, _ := d.readEnvironments(name).Lookup(name).Existing()
	id, ok := existing.DeploymentPatternID(pattern)
	if !ok {
		return invariant.Violated[observation.DeploymentPatternID]("github: deployment pattern %s %q to remove is not in the read of environment %q before the update", pattern.Type, pattern.Name, name.String())
	}
	return id
}

// ruleset は、承認時に予定した Ruleset の ID を返す。名前 name は止まるときのメッセージにだけ使う。
func (d UpdateDestination) ruleset(name setting.RulesetName) observation.RulesetID {
	if !d.hasRulesetID {
		return invariant.Violated[observation.RulesetID]("github: no anticipated ID of ruleset %q", name.String())
	}
	return d.rulesetID
}

// readEnvironments は、材料に持つ更新直前に観測した Environment の一覧を返す。名前 name は止まるときのメッセージにだけ使う。
// 一覧を持たないときは止まる。ゼロ値の一覧から引くと、読んでいない Environment を存在しないものとして扱うため。
func (d UpdateDestination) readEnvironments(name setting.EnvironmentName) observation.Environments {
	if !d.hasEnvironments {
		return invariant.Violated[observation.Environments]("github: no read of environments to address environment %q", name.String())
	}
	return d.environments
}
