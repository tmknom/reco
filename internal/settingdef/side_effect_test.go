package settingdef

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestSideEffectKinds は、SideEffectKinds が side_effect.go で宣言したすべての種類を宣言の並びで返すことを確かめる。
// 種類は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestSideEffectKinds(t *testing.T) {
	var want []SideEffectKind
	for i := range declaredConstantCount(t, "side_effect.go", "SideEffectKind") {
		want = append(want, SideEffectKind(i+1))
	}
	if got := SideEffectKinds(); !slices.Equal(got, want) {
		t.Errorf("SideEffectKinds() = %v, want %v", got, want)
	}
}

func TestSideEffectKind_ObservedSetting(t *testing.T) {
	cases := []struct {
		name   string
		kind   SideEffectKind
		want   setting.Key
		wantOK bool
	}{
		{name: "a kind of a discarding condition is observed on the lower setting", kind: SideEffectSelectedActionsDiscarded, want: setting.HasProjects, wantOK: true},
		{name: "a kind of an explicit value side effect is observed on the affected setting", kind: SideEffectPreventSelfReviewDiscarded, want: setting.AllowRebaseMerge, wantOK: true},
		{name: "a kind of a dependency is observed on the dependent setting", kind: SideEffectPushProtectionDisabled, want: setting.HasWiki, wantOK: true},
		{name: "a kind of an unobserved setting is not observed", kind: SideEffectDependencyGraphEnabled},
		{name: "a kind of the environment deletion is not observed", kind: SideEffectEnvironmentVariablesDeleted},
	}
	d := testDefinitions()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.kind.ObservedSetting(d)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ObservedSetting() = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
