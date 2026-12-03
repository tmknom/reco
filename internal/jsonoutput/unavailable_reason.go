package jsonoutput

import (
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
)

// UnavailableReason は、観測不能の理由 reason を JSON の語で返す。
func UnavailableReason(reason github.UnavailableReason) string {
	switch reason {
	case github.UnavailableActionsDisabled:
		return "actions_disabled"
	case github.UnavailableNotInUse:
		return "not_in_use"
	case github.UnavailablePublicRepository:
		return "public_repository"
	case github.UnavailableEnvironmentAbsent:
		return "environment_absent"
	case github.UnavailableExistenceUnknown:
		return "existence_unknown"
	case github.UnavailablePrivateRepository:
		return "private_repository"
	case github.UnavailableUninterpretedParts:
		return "uninterpreted_parts"
	case github.UnavailableUnknownValue:
		return "unknown_value"
	case github.UnavailableNotReturned:
		return "not_returned"
	case github.UnavailableDefaultSetupNotConfigured:
		return "default_setup_not_configured"
	}
	return invariant.UnhandledCase[string](reason)
}
