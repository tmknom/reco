package e2e

import (
	"context"
	"strings"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-007 INV-003
func TestPlan_WithPlannedChanges_LeavesRepositoryUnchanged(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
		s.HasProjects = true
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      has_projects: false
`)
	before := repo.State()

	code := cmd.ExecuteWith(context.Background(), []string{"plan", "--detailed-exitcode"}, environment(t, workDir, unreadStdin{t}), dependencies(server))

	if code != 2 {
		t.Errorf("got exit code %d, want 2 for a plan with planned changes", code)
	}
	if got := repo.State(); got != before {
		t.Errorf("got state %+v after plan, want it unchanged from %+v", got, before)
	}
	for _, line := range server.RequestLines() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("got request %s, want only reads", line)
		}
	}
}
