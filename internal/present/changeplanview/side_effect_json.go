package changeplanview

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/present/observationview"
	"github.com/tmknom/reco/internal/settingdef"
)

// sideEffect は、変更に伴う副作用の JSON 表現。種類によって、影響を受ける設定とその計画時の観測結果か、消える変数か Secret の一覧を持つ。
type sideEffect struct {
	Kind string `json:"kind"`
	// Setting と Current は、reco が観測する設定に及ぶ種類だけが持つ。
	Setting *observationview.Identifier  `json:"setting,omitempty"`
	Current *observationview.Observation `json:"current,omitempty"`
	// Variables と Secrets は、それぞれ一緒に消える変数と Secret の種類だけが持つ。Change Planning は一覧が空の副作用を作らないため、[] は出ない。
	Variables []variableItem `json:"variables,omitzero"`
	Secrets   []secretItem   `json:"secrets,omitzero"`
}

// variableItem は、一緒に消える Environment Variable の名前と値。show の一覧の要素と同じ形にする。
type variableItem struct {
	Variable string `json:"variable"`
	observationview.ItemObservation
}

// secretItem は、一緒に消える Environment Secret の名前。reco は値を読まず、更新日時は変更前提で比べるためだけに読むため、名前だけを持つ。
type secretItem struct {
	Secret string `json:"secret"`
}

func sideEffectsOf(s changeplan.SettingPlan) []sideEffect {
	effects := make([]sideEffect, 0, len(s.SideEffects))
	for _, effect := range s.SideEffects {
		effects = append(effects, sideEffectOf(s, effect))
	}
	return effects
}

// sideEffectOf は、変更予定 s の副作用 effect の JSON 表現を返す。消える一覧は、副作用ではなく s の削除で失われるものから読む。
func sideEffectOf(s changeplan.SettingPlan, effect changeplan.SideEffect) sideEffect {
	e := sideEffect{Kind: sideEffectKindWord(effect.Kind)}
	if unit, ok := s.SideEffectSetting(effect); ok {
		identifier, current := observationview.IdentifierOf(unit), observationview.ObservationOf(unit.Key(), effect.Observed)
		e.Setting, e.Current = &identifier, &current
	}
	if effect.Kind == settingdef.SideEffectEnvironmentVariablesDeleted {
		for _, v := range s.SideEffectEnvironmentDeletionLoss().Variables {
			e.Variables = append(e.Variables, variableItem{Variable: v.Name, ItemObservation: observationview.VariableItemObservation(v)})
		}
	}
	if effect.Kind == settingdef.SideEffectEnvironmentSecretsDeleted {
		for _, secret := range s.SideEffectEnvironmentDeletionLoss().Secrets {
			e.Secrets = append(e.Secrets, secretItem{Secret: secret.Name})
		}
	}
	return e
}

func sideEffectKindWord(kind settingdef.SideEffectKind) string {
	switch kind {
	case settingdef.SideEffectSelectedActionsDiscarded:
		return "selected_actions_discarded"
	case settingdef.SideEffectDependencyGraphEnabled:
		return "dependency_graph_enabled"
	case settingdef.SideEffectDependencyGraphDisabled:
		return "dependency_graph_disabled"
	case settingdef.SideEffectDependabotSecurityUpdatesDisabled:
		return "dependabot_security_updates_disabled"
	case settingdef.SideEffectPushProtectionDisabled:
		return "push_protection_disabled"
	case settingdef.SideEffectPreventSelfReviewDiscarded:
		return "prevent_self_review_discarded"
	case settingdef.SideEffectEnvironmentVariablesDeleted:
		return "environment_variables_deleted"
	case settingdef.SideEffectEnvironmentSecretsDeleted:
		return "environment_secrets_deleted"
	case settingdef.SideEffectDefaultSetupLanguagesDiscarded:
		return "default_setup_languages_discarded"
	case settingdef.SideEffectDefaultSetupQuerySuiteDiscarded:
		return "default_setup_query_suite_discarded"
	case settingdef.SideEffectDefaultSetupThreatModelDiscarded:
		return "default_setup_threat_model_discarded"
	case settingdef.SideEffectDefaultSetupTreatedAsNotConfigured:
		return "default_setup_treated_as_not_configured"
	}
	return invariant.UnhandledCase[string](kind)
}
