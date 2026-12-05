package apply

import (
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestCreatedEnvironments_Add は、完了した論理的な設定変更が作成した Environment を、作成のあと最初の観測から引いて持つ規則を確かめる。
//
//trace:checks INV-004 FR-010
func TestCreatedEnvironments_Add(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	observedWith := func(existing ...github.Environment) github.ObservationResult {
		return github.ObservationResult{RepositoryID: 1, Environments: environments(existing...)}
	}
	cases := []struct {
		name   string
		add    func(c *createdEnvironments)
		wantID github.EnvironmentID
		want   bool
	}{
		{
			name: "creation without a later update holds the environment read after the update",
			add: func(c *createdEnvironments) {
				c.add(creationChange(t, "production"), []github.ObservationResult{observedWith()}, observedWith(observedEnvironment(8, "Production", setting.DeploymentBranchPolicyAll)))
			},
			wantID: 8, want: true,
		},
		{
			// 後の観測を使うと、そのあいだに作り直された Environment を基準にしてしまう
			name: "creation with later updates holds the environment read before the first update after the creation, not the one read after the change",
			add: func(c *createdEnvironments) {
				creation := creationWithPatternsChange(t, "production", selectedPolicy(branchPattern("main")))
				before := []github.ObservationResult{observedWith(), observedWith(selectedEnvironment(8, "production", nil))}
				c.add(creation, before, observedWith(selectedEnvironment(9, "production", nil)))
			},
			wantID: 8, want: true,
		},
		{
			name: "change without a creation holds nothing",
			add: func(c *createdEnvironments) {
				approved := observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll)
				c.add(modeChange(t, "production", approved, setting.DeploymentBranchPolicyProtectedBranches), []github.ObservationResult{observedWith(approved)}, observedWith(approved))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var created createdEnvironments
			tc.add(&created)
			got, ok := created.environments.Lookup(production).Existing()
			if ok != tc.want || got.ID != tc.wantID {
				t.Errorf("created environment = %+v, %v, want ID %v, %v", got, ok, tc.wantID, tc.want)
			}
		})
	}

	t.Run("creation not existing after the update panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("add() did not panic")
			}
		}()
		var created createdEnvironments
		created.add(creationChange(t, "production"), []github.ObservationResult{observedWith()}, observedWith())
	})
}
