package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func TestMismatchCause_Applies(t *testing.T) {
	cause := MismatchedBecause(setting.HasWiki, CauseWikiUnavailable, setting.BoolValue(true))
	cases := []struct {
		name    string
		desired setting.Value
		want    bool
	}{
		{name: "a cause applies to the desired value it names", desired: setting.BoolValue(true), want: true},
		{name: "a cause does not apply to another desired value", desired: setting.BoolValue(false), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cause.Applies(tc.desired); got != tc.want {
				t.Errorf("Applies(%v) = %v, want %v", tc.desired, got, tc.want)
			}
		})
	}
}
