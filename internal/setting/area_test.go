package setting

import (
	"slices"
	"testing"
)

// TestAreas は、どの管理の単位の形が属する設定の領域も Areas に含まれることを確かめる。
// 定数を足して Areas に足し忘れると、すべての設定の領域を読む観測 (状態確認) がその領域を読まなくなるため。
//
//trace:checks FR-004
func TestAreas(t *testing.T) {
	resourceKeys := []Key{
		RepositoryVariable, EnvironmentResource, EnvironmentDeploymentBranchPolicy, EnvironmentReviewerSet,
		EnvironmentPreventSelfReview, EnvironmentWaitTimer, EnvironmentAdminBypass, EnvironmentVariable, RulesetResource,
	}
	areas := Areas()
	for _, key := range append(RepositorySettingUnits(), resourceKeys...) {
		if area := key.Area(); !slices.Contains(areas, area) {
			t.Errorf("Areas() = %v, want it to contain %v of %q", areas, area, key)
		}
	}
}
