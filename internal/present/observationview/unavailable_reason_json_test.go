package observationview

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestUnavailableReason は、語を理由の種類と設定によらない列挙だけから決め、上位の設定は語でなく関わる設定の識別で示すことを確かめる。
//
//trace:checks QR-002
func TestUnavailableReason(t *testing.T) {
	cases := []struct {
		name        string
		reason      observation.UnavailableReason
		want        string
		wantRelated []Identifier
	}{
		{
			name: "actions disabled is not used by the upper setting actions enabled", reason: observation.UpperSettingState(setting.ActionsEnabled),
			want: "not_used_by_upper_setting", wantRelated: []Identifier{{Key: "actions.permissions.enabled"}},
		},
		{name: "public repository", reason: observation.RepositoryVisibility(repository.VisibilityPublic), want: "public_repository"},
		{name: "private repository", reason: observation.RepositoryVisibility(repository.VisibilityPrivate), want: "private_repository"},
		{name: "an absent environment is an absent parent", reason: observation.ParentExistence(setting.EnvironmentResource), want: "parent_absent"},
		{name: "existence unknown", reason: observation.UnverifiableExistenceUnknown, want: "existence_unknown"},
		{name: "uninterpreted parts", reason: observation.UnverifiableUninterpretedParts, want: "uninterpreted_parts"},
		{name: "unknown value", reason: observation.UnverifiableUnknownValue, want: "unknown_value"},
		{name: "not returned", reason: observation.UnverifiableNotReturned, want: "not_returned"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, related := UnavailableReason(tc.reason)
			if got != tc.want {
				t.Errorf("UnavailableReason(%v) = %q, want %q", tc.reason, got, tc.want)
			}
			if !reflect.DeepEqual(related, tc.wantRelated) {
				t.Errorf("related settings of %v = %+v, want %+v", tc.reason, related, tc.wantRelated)
			}
		})
	}
}

// TestUnavailableReason_ReasonOutsideTheEnumerationPanics は、列挙の範囲外の理由を、ほかの語で黙って示さないことを確かめる。
func TestUnavailableReason_ReasonOutsideTheEnumerationPanics(t *testing.T) {
	cases := []struct {
		name   string
		reason observation.UnavailableReason
	}{
		{name: "nil reason", reason: nil},
		{name: "undefined unverifiable reason", reason: observation.UnverifiableReason(0)},
		{name: "zero visibility condition", reason: observation.VisibilityCondition{}},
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

// TestReasonWithoutRelatedSettings は、関わる設定を出さない所に、関わる設定を伴う理由を黙って語だけで示さないことを確かめる。
func TestReasonWithoutRelatedSettings(t *testing.T) {
	if got := reasonWithoutRelatedSettings(observation.RepositoryVisibility(repository.VisibilityPrivate)); got != "private_repository" {
		t.Errorf("reasonWithoutRelatedSettings() = %q, want %q", got, "private_repository")
	}
	t.Run("a reason with related settings panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("reasonWithoutRelatedSettings() did not panic")
			}
		}()
		reasonWithoutRelatedSettings(observation.UpperSettingState(setting.ActionsEnabled))
	})
}
