package observationview

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks QR-002
func TestUnavailableReason(t *testing.T) {
	cases := []struct {
		reason observation.UnavailableReason
		want   string
	}{
		{reason: observation.UpperSettingState(setting.ActionsEnabled), want: "actions_disabled"},
		{reason: observation.UpperSettingState(setting.DefaultSetupState), want: "default_setup_not_configured"},
		{reason: observation.UpperSettingState(setting.AllowedActions), want: "not_in_use"},
		{reason: observation.RepositoryVisibility(repository.VisibilityPublic), want: "public_repository"},
		{reason: observation.RepositoryVisibility(repository.VisibilityPrivate), want: "private_repository"},
		{reason: observation.ParentExistence(setting.EnvironmentResource), want: "environment_absent"},
		{reason: observation.UnverifiableExistenceUnknown, want: "existence_unknown"},
		{reason: observation.UnverifiableUninterpretedParts, want: "uninterpreted_parts"},
		{reason: observation.UnverifiableUnknownValue, want: "unknown_value"},
		{reason: observation.UnverifiableNotReturned, want: "not_returned"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := UnavailableReason(tc.reason); got != tc.want {
				t.Errorf("UnavailableReason(%v) = %q, want %q", tc.reason, got, tc.want)
			}
		})
	}
}

func TestUnavailableReason_ReasonWithoutWordPanics(t *testing.T) {
	cases := []struct {
		name   string
		reason observation.UnavailableReason
	}{
		{name: "nil reason", reason: nil},
		{name: "undefined unverifiable reason", reason: observation.UnverifiableReason(0)},
		{name: "zero upper setting state condition", reason: observation.UpperSettingStateCondition{}},
		{name: "zero visibility condition", reason: observation.VisibilityCondition{}},
		{name: "zero parent existence condition", reason: observation.ParentExistenceCondition{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("UnavailableReason() did not panic")
				}
			}()
			UnavailableReason(tc.reason)
		})
	}
}
