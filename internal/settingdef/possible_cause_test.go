package settingdef

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestPossibleCauseKinds は、PossibleCauseKinds が possible_cause.go で宣言したすべての種類を宣言の並びで返すことを確かめる。
// 種類は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestPossibleCauseKinds(t *testing.T) {
	var want []PossibleCauseKind
	for i := range declaredConstantCount(t, "possible_cause.go", "PossibleCauseKind") {
		want = append(want, PossibleCauseKind(i+1))
	}
	if got := PossibleCauseKinds(); !slices.Equal(got, want) {
		t.Errorf("PossibleCauseKinds() = %v, want %v", got, want)
	}
}

func TestPossibleCause_Applies(t *testing.T) {
	cause := CauseWhen(setting.HasWiki, CauseWikiUnavailable, setting.BoolValue(true))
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

func TestDefinitions_PossibleCausesOf(t *testing.T) {
	d := Definitions{PossibleCauses: []PossibleCause{
		CauseWhen(setting.HasWiki, CauseWikiUnavailable, setting.BoolValue(true)),
		CauseWhen(setting.HasWiki, CauseAutoMergeUnavailable, setting.BoolValue(false)),
		CauseWhen(setting.AllowAutoMerge, CauseAutoMergeUnavailable, setting.BoolValue(true)),
	}}
	if got := d.PossibleCausesOf(setting.HasWiki); len(got) != 2 || got[0].Kind() != CauseWikiUnavailable || got[1].Kind() != CauseAutoMergeUnavailable {
		t.Errorf("PossibleCausesOf(%s) = %+v, want the two causes in order", setting.HasWiki, got)
	}
	if got := d.PossibleCausesOf(setting.HasIssues); got != nil {
		t.Errorf("PossibleCausesOf(%s) = %+v, want nil", setting.HasIssues, got)
	}
}

// TestAll_PossibleCauses は、原因の候補の事実が、General の設計、Environments の設計の更新方式が挙げる候補と一致することを確かめる。
// Default setup の構成の検証が終わっていない候補は、更新エンドポイントの契約の受け付けたあとも処理を続ける設定から導くため、事実に含めない。
func TestAll_PossibleCauses(t *testing.T) {
	type fact struct {
		setting setting.Key
		kind    PossibleCauseKind
	}
	var got []fact
	for _, c := range All().PossibleCauses {
		got = append(got, fact{setting: c.Setting(), kind: c.Kind()})
	}
	want := []fact{
		{setting: setting.AllowAutoMerge, kind: CauseAutoMergeUnavailable},
		{setting: setting.HasWiki, kind: CauseWikiUnavailable},
		{setting: setting.EnvironmentResource, kind: CauseEnvironmentCreatedByWorkflow},
	}
	if !slices.Equal(got, want) {
		t.Errorf("All().PossibleCauses = %+v, want %+v", got, want)
	}
	d := All()
	for _, tc := range []struct {
		key     setting.Key
		desired setting.Value
	}{
		{key: setting.AllowAutoMerge, desired: setting.BoolValue(true)},
		{key: setting.HasWiki, desired: setting.BoolValue(true)},
		{key: setting.EnvironmentResource, desired: setting.Absent()},
	} {
		if causes := d.PossibleCausesOf(tc.key); len(causes) != 1 || !causes[0].Applies(tc.desired) {
			t.Errorf("PossibleCausesOf(%s) = %+v, want one cause applying to %v", tc.key, causes, tc.desired)
		}
	}
	for _, tc := range []struct {
		key     setting.Key
		desired setting.Value
	}{
		{key: setting.AllowAutoMerge, desired: setting.BoolValue(false)},
		{key: setting.HasWiki, desired: setting.BoolValue(false)},
		{key: setting.EnvironmentResource, desired: setting.Present()},
	} {
		if causes := d.PossibleCausesOf(tc.key); len(causes) != 1 || causes[0].Applies(tc.desired) {
			t.Errorf("PossibleCausesOf(%s) = %+v, want one cause not applying to %v", tc.key, causes, tc.desired)
		}
	}
}
