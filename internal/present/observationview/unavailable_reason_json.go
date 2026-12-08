package observationview

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// UnavailableReason は、観測不能の理由 reason を JSON の語で返す。
func UnavailableReason(reason observation.UnavailableReason) string {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		return unverifiableReason(reason)
	case observation.UpperSettingStateCondition:
		return upperSettingStateWord(reason)
	case observation.VisibilityCondition:
		switch reason.Visibility() {
		case repository.VisibilityPublic:
			return "public_repository"
		case repository.VisibilityPrivate:
			return "private_repository"
		}
	case observation.ParentExistenceCondition:
		if reason.Parent() == setting.EnvironmentResource {
			return "environment_absent"
		}
	}
	return invariant.UnhandledCase[string](reason)
}

func unverifiableReason(reason observation.UnverifiableReason) string {
	switch reason {
	case observation.UnverifiableUnknownValue:
		return "unknown_value"
	case observation.UnverifiableNotReturned:
		return "not_returned"
	case observation.UnverifiableUninterpretedParts:
		return "uninterpreted_parts"
	case observation.UnverifiableExistenceUnknown:
		return "existence_unknown"
	}
	return invariant.UnhandledCase[string](reason)
}

// upperSettingStateWord は、上位の設定の状態の取得条件 condition を JSON の語で返す。語のない条件を別の語で出さないよう、どれにも当たらなければ止まる。
// setting.Key の switch にすると exhaustive がすべての設定の case を求めるため、if で比べる。
func upperSettingStateWord(condition observation.UpperSettingStateCondition) string {
	upper := condition.Upper()
	if upper == setting.ActionsEnabled {
		return "actions_disabled"
	}
	if upper == setting.AllowedActions {
		return "not_in_use"
	}
	if upper == setting.DefaultSetupState {
		return "default_setup_not_configured"
	}
	return invariant.UnhandledCase[string](condition)
}
