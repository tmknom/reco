package jsonoutput

import (
	"testing"

	"github.com/tmknom/reco/internal/github"
)

//trace:checks QR-002
func TestUnavailableReason(t *testing.T) {
	cases := []struct {
		reason github.UnavailableReason
		want   string
	}{
		{reason: github.UnavailableActionsDisabled, want: "actions_disabled"},
		{reason: github.UnavailableDefaultSetupNotConfigured, want: "default_setup_not_configured"},
		{reason: github.UnavailableNotInUse, want: "not_in_use"},
		{reason: github.UnavailablePublicRepository, want: "public_repository"},
		{reason: github.UnavailablePrivateRepository, want: "private_repository"},
		{reason: github.UnavailableEnvironmentAbsent, want: "environment_absent"},
		{reason: github.UnavailableExistenceUnknown, want: "existence_unknown"},
		{reason: github.UnavailableUninterpretedParts, want: "uninterpreted_parts"},
		{reason: github.UnavailableUnknownValue, want: "unknown_value"},
		{reason: github.UnavailableNotReturned, want: "not_returned"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := UnavailableReason(tc.reason); got != tc.want {
				t.Errorf("UnavailableReason(%d) = %q, want %q", tc.reason, got, tc.want)
			}
		})
	}
}

func TestUnavailableReason_UndefinedReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("UnavailableReason() did not panic")
		}
	}()
	UnavailableReason(github.UnavailableReason(0))
}
