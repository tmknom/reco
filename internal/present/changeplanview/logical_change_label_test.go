package changeplanview

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestLogicalChangeLabel は、論理的な設定変更を示す名前が、管理設定の名前を渡した並びのまま " + " でつないだものであることを確かめる (表示仕様の変更結果)。
func TestLogicalChangeLabel(t *testing.T) {
	cases := []struct {
		name  string
		units []setting.Unit
		want  string
	}{
		{
			name:  "two settings are joined in the given order",
			units: []setting.Unit{setting.RepositorySettingUnit(setting.AllowSquashMerge), setting.RepositorySettingUnit(setting.AllowMergeCommit)},
			want:  "general.allow_squash_merge + general.allow_merge_commit",
		},
		{
			name:  "a repository resource is shown with its name",
			units: []setting.Unit{setting.RepositoryVariableUnit(mustVariableName(t, "NEW_VARIABLE"))},
			want:  "actions.variables.NEW_VARIABLE",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LogicalChangeLabel(tc.units); got != tc.want {
				t.Errorf("LogicalChangeLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}
