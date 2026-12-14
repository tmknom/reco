package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestImmutableSubjectKept は、immutable subject の強制を候補にする条件が、宣言した false が true のまま残ったことだけで説明できる不一致に限られることを確かめる。
func TestImmutableSubjectKept(t *testing.T) {
	subject := func(keys []string, immutable *bool) setting.Value {
		return setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: keys, UseImmutableSubject: immutable})
	}
	on, off := true, false
	cases := []struct {
		name     string
		observed setting.Value
		desired  setting.Value
		want     bool
	}{
		{name: "declared false observed true applies", observed: subject([]string{"repo"}, &on), desired: subject([]string{"repo"}, &off), want: true},
		{name: "another item also differing does not apply", observed: subject([]string{"repo"}, &on), desired: subject([]string{"repo", "ref"}, &off), want: false},
		{name: "declared true does not apply", observed: subject([]string{"repo"}, &off), desired: subject([]string{"repo"}, &on), want: false},
		{name: "omitted item does not apply", observed: subject([]string{"repo"}, &on), desired: subject([]string{"repo", "ref"}, nil), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := immutableSubjectKept(tc.observed, tc.desired); got != tc.want {
				t.Errorf("immutableSubjectKept(%v, %v) = %v, want %v", tc.observed, tc.desired, got, tc.want)
			}
		})
	}
}
