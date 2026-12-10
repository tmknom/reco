package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func TestTransitionNote_Applies(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	conditional := NoteWhen(setting.HasWiki, NoteOIDCSubjectChanged, func(observed, desired setting.Value) bool { return !observed.Bool() && desired.Bool() })
	cases := []struct {
		name     string
		note     TransitionNote
		observed setting.Value
		desired  setting.Value
		want     bool
	}{
		{name: "a note on every change applies to any transition", note: NoteOnEveryChange(setting.HasWiki, NoteDefaultBranchChanged), observed: enabled, desired: disabled, want: true},
		{name: "a conditional note applies when the condition holds", note: conditional, observed: disabled, desired: enabled, want: true},
		{name: "a conditional note does not apply when the condition fails", note: conditional, observed: enabled, desired: disabled, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.note.Applies(tc.observed, tc.desired); got != tc.want {
				t.Errorf("Applies(%v, %v) = %v, want %v", tc.observed, tc.desired, got, tc.want)
			}
		})
	}
}
