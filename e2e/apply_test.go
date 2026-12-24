package e2e

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-008
func TestApply_AllSettingsMatch_EndsWithoutApprovalOrUpdate(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = true
		s.HasProjects = false
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      has_projects: false
`)
	before := repo.State()

	code := cmd.ExecuteWith(context.Background(), []string{"apply"}, environment(t, workDir, unreadStdin{t}), dependencies(server))

	if code != 0 {
		t.Errorf("got exit code %d, want 0", code)
	}
	if got := repo.State(); got != before {
		t.Errorf("got state %+v after apply, want it unchanged from %+v", got, before)
	}
	for _, line := range server.RequestLines() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("got request %s, want only reads", line)
		}
	}
}

//trace:checks FR-011 FR-012
func TestApply_Approved_MakesRepositoryMatchDeclaration_ThenPlanHasNoChanges(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
		s.HasIssues = true
		s.HasProjects = true
		s.WebCommitSignoffRequired = false
		s.AllowSquashMerge = true
		s.AllowMergeCommit = true
		s.AllowRebaseMerge = true
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      has_projects: false
      allow_rebase_merge: false
`)
	// 宣言していない項目は、もとの値のまま残る
	want := githubtest.RepositoryState{
		DeleteBranchOnMerge:      true,
		HasIssues:                true,
		HasProjects:              false,
		WebCommitSignoffRequired: false,
		AllowSquashMerge:         true,
		AllowMergeCommit:         true,
		AllowRebaseMerge:         false,
	}

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve"}, environment(t, workDir, unreadStdin{t}), dependencies(server))

	if code != 0 {
		t.Errorf("got exit code %d from apply, want 0", code)
	}
	if got := repo.State(); got != want {
		t.Errorf("got state %+v after apply, want %+v", got, want)
	}
	// 完了は更新の成功応答だけで判断しないため、最後の更新要求のあとにリポジトリを読み直している
	requests := server.RequestLines()
	if last := len(requests) - 1; last < 0 || requests[last] != "GET /repos/owner/repo" || !slices.Contains(requests, "PATCH /repos/owner/repo") {
		t.Errorf("got requests %v, want updates followed by a read of the repository", requests)
	}
	if code := cmd.ExecuteWith(context.Background(), []string{"plan", "--detailed-exitcode"}, environment(t, workDir, unreadStdin{t}), dependencies(server)); code != 0 {
		t.Errorf("got exit code %d from plan after apply, want 0 for a plan without planned changes", code)
	}
}
