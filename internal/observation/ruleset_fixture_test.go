package observation

import "github.com/tmknom/reco/internal/setting"

// interpretedRulesetValue は、全体を解釈できた Ruleset の値で、GitHub が詳細で返す形と同じく ref_name と空の集合を持つ。
func interpretedRulesetValue() setting.Ruleset {
	return setting.Ruleset{
		Target:       setting.RulesetTargetBranch,
		Enforcement:  setting.RulesetEnforcementActive,
		Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{}, Exclude: []string{}}},
		BypassActors: []setting.BypassActor{},
		Rules:        []setting.RulesetRule{setting.DeletionRule()},
	}
}

// existingRulesetObservation、absentRulesetObservation、unavailableRulesetObservation は、Rulesets.Lookup を通さずに状態を決めて作る Ruleset の観測結果。
func existingRulesetObservation(ruleset Ruleset) RulesetObservation {
	return RulesetObservation{resourceObservation[Ruleset]{state: resourceExisting, existing: ruleset}}
}

func absentRulesetObservation() RulesetObservation {
	return RulesetObservation{resourceObservation[Ruleset]{state: resourceAbsent}}
}

func unavailableRulesetObservation(reason UnavailableReason) RulesetObservation {
	return RulesetObservation{resourceObservation[Ruleset]{state: resourceUnavailable, reason: reason}}
}
