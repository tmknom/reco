package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func TestMismatchCause_Applies(t *testing.T) {
	cases := []struct {
		name     string
		cause    MismatchCause
		observed setting.Value
		desired  setting.Value
		want     bool
	}{
		{name: "a cause applies to the desired value it names", cause: MismatchedBecause(setting.HasWiki, CauseWikiUnavailable, setting.BoolValue(true)), observed: setting.BoolValue(false), desired: setting.BoolValue(true), want: true},
		{name: "a cause does not apply to another desired value", cause: MismatchedBecause(setting.HasWiki, CauseWikiUnavailable, setting.BoolValue(true)), observed: setting.BoolValue(true), desired: setting.BoolValue(false), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cause.Applies(tc.observed, tc.desired); got != tc.want {
				t.Errorf("Applies(%v, %v) = %v, want %v", tc.observed, tc.desired, got, tc.want)
			}
		})
	}
}
