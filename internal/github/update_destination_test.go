package github

import (
	"strings"
	"testing"
)

// TestUpdateDestination_DeploymentPatternIDWithoutTheRead は、Environment の一覧を材料に持たない宛先から取り除く個別パターンの ID を引くと、
// ゼロ値の一覧を存在しない Environment として引かずに、一覧を読んでいないことで止まることを確かめる。
func TestUpdateDestination_DeploymentPatternIDWithoutTheRead(t *testing.T) {
	defer func() {
		if message, _ := recover().(string); !strings.Contains(message, "no read of environments") {
			t.Errorf("deploymentPatternID() stopped with %q, want it to stop on no read of environments", message)
		}
	}()
	_ = UpdateDestination{}.deploymentPatternID(mustEnvironmentName(t, "production"), samplePattern)
}
