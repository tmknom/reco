package settingdef

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestMergeMethodsConstraint は、マージ方式の組み合わせの制約が YAML 設定仕様の表の並びの3つのマージ方式で、設定の定義の組み合わせの制約と同じであることを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestMergeMethodsConstraint(t *testing.T) {
	want := []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}
	if got := MergeMethodsConstraint(); !slices.Equal(got.Members, want) {
		t.Errorf("MergeMethodsConstraint() = %+v, want members %v", got, want)
	}
	if got, ok := All().CombinationConstraintOf(setting.AllowSquashMerge); !ok || !slices.Equal(got.Members, want) {
		t.Errorf("CombinationConstraintOf(%s) = (%+v, %t), want the merge methods constraint", setting.AllowSquashMerge, got, ok)
	}
}
