package e2e

import (
	"context"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-002
func TestApply_RepoSelected_SendsNoRequestToOtherRepositories(t *testing.T) {
	fake := githubtest.NewFake(t)
	other := fake.AddPublicRepository("owner", "other")
	other.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	selected := fake.AddPublicRepository("owner", "selected")
	selected.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/other
    general:
      delete_branch_on_merge: true
  - name: owner/selected
    general:
      delete_branch_on_merge: true
`)

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--repo", "owner/selected"}, environment(t, workDir, unreadStdin{t}), dependencies(server))

	if code != 0 {
		t.Errorf("got exit code %d, want 0", code)
	}
	if !selected.State().DeleteBranchOnMerge {
		t.Error("got delete_branch_on_merge disabled on the selected repository, want it enabled as declared")
	}
	for _, request := range server.Requests() {
		if request.Path != "/repos/owner/selected" {
			t.Errorf("got request %s %s, want requests only to the selected repository", request.Method, request.Path)
		}
	}
}
