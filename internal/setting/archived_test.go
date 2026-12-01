package setting

import (
	"slices"
	"testing"
)

// TestKey_RejectedWhileArchived は、GitHub がアーカイブ済みのリポジトリで更新を拒否する設定が、Topics とアーカイブ状態を除く General と Ruleset であることを確かめる (General の設計の適用可能性と副作用)。
func TestKey_RejectedWhileArchived(t *testing.T) {
	cases := []struct {
		key  Key
		want bool
	}{
		{key: HasIssues, want: true},
		{key: RulesetResource, want: true},
		{key: Topics, want: false},
		{key: Archived, want: false},
		{key: ActionsEnabled, want: false},
	}
	for _, tc := range cases {
		if got := tc.key.RejectedWhileArchived(); got != tc.want {
			t.Errorf("%s.RejectedWhileArchived() = %t, want %t", tc.key, got, tc.want)
		}
	}
}

// TestUnobservableWhileArchived は、アーカイブのあいだ reco が観測できない設定が、Secret scanning の有効状態を除く Security の設定で、
// 管理の単位の並びであることを確かめる (Security の設計の観測)。管理の単位から導いて比べ、Security の設定を足したときの足し忘れを検出する。
func TestUnobservableWhileArchived(t *testing.T) {
	var want []Key
	for _, key := range RepositorySettingUnits() {
		if key.Area() >= AreaDependabot && key.Area() <= AreaCodeScanningDefaultSetup && key != SecretScanningEnabled {
			want = append(want, key)
		}
	}
	if got := UnobservableWhileArchived(); !slices.Equal(got, want) {
		t.Errorf("UnobservableWhileArchived() = %v, want %v", got, want)
	}
}

// TestStoppedWhileArchived は、アーカイブのあいだ止まる設定が、どれもアーカイブのあいだ観測できない設定であることを確かめる。
func TestStoppedWhileArchived(t *testing.T) {
	got := StoppedWhileArchived()
	unobservable := UnobservableWhileArchived()
	for _, key := range got {
		if !slices.Contains(unobservable, key) {
			t.Errorf("%s is stopped while archived but not in UnobservableWhileArchived()", key)
		}
	}
}
