package e2e

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-013 INV-005
func TestApply_UpdateRejected_SendsNoFurtherUpdateAndReportsFailedAndNotAttempted(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
		s.HasProjects = true
	})
	saboteur := githubtest.NewSaboteur(t, fake)
	saboteur.Fail(http.MethodPatch, "/repos/owner/repo", http.StatusForbidden)
	server := githubtest.NewServer(t, saboteur)
	// 二つの設定は、別々の論理的な設定変更になる
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      has_projects: false
`)
	var stdout bytes.Buffer
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	// 拒否された更新要求のほかに更新要求がなければ、後続の更新も、同じ要求の再送もない
	requests := server.RequestLines()
	updates := slices.DeleteFunc(slices.Clone(requests), func(line string) bool { return line == "GET /repos/owner/repo" })
	if !slices.Equal(updates, []string{"PATCH /repos/owner/repo"}) {
		t.Errorf("got requests %v, want the rejected update to be the only request other than reads of the repository", requests)
	}
	got := decodeResult(t, &stdout)
	if got.Status != "not_completed" {
		t.Errorf("got status %q, want not_completed", got.Status)
	}
	if len(got.Repositories) != 1 || len(got.Repositories[0].LogicalChanges) != 2 {
		t.Fatalf("got repositories %+v, want one repository with two logical changes", got.Repositories)
	}
	rejected, following := got.Repositories[0].LogicalChanges[0], got.Repositories[0].LogicalChanges[1]
	if rejected.Result != "failed" || rejected.Reason != "update_rejected" {
		t.Errorf("got logical change %+v whose update was rejected, want failed, update_rejected", rejected)
	}
	if following.Result != "not_attempted" || following.Reason != "preceding_change_not_completed" {
		t.Errorf("got logical change %+v after the rejected one, want not_attempted, preceding_change_not_completed", following)
	}
}

//trace:checks FR-012
func TestApply_UpdateAcceptedWithoutEffect_DoesNotReportCompleted(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	saboteur := githubtest.NewSaboteur(t, fake)
	saboteur.AcceptRepositoryUpdateWithoutEffect("owner", "repo")
	server := githubtest.NewServer(t, saboteur)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
`)
	var stdout bytes.Buffer
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	got := decodeResult(t, &stdout)
	if got.Status != "not_completed" {
		t.Errorf("got status %q, want not_completed", got.Status)
	}
	if len(got.Repositories) != 1 || len(got.Repositories[0].LogicalChanges) != 1 {
		t.Fatalf("got repositories %+v, want one repository with one logical change", got.Repositories)
	}
	if change := got.Repositories[0].LogicalChanges[0]; change.Result != "failed" || change.Reason != "desired_state_mismatched" {
		t.Errorf("got logical change %+v, want failed, desired_state_mismatched", change)
	}
}

//trace:checks INV-005
func TestApply_UpdateAcceptedWithoutEffect_SendsNoFurtherUpdateAndReportsFailedAndNotAttempted(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
		s.HasProjects = true
	})
	saboteur := githubtest.NewSaboteur(t, fake)
	saboteur.AcceptRepositoryUpdateWithoutEffect("owner", "repo")
	server := githubtest.NewServer(t, saboteur)
	// 二つの設定は、別々の論理的な設定変更になる
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      has_projects: false
`)
	var stdout bytes.Buffer
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	// 反映されなかった更新要求のほかに更新要求がなければ、後続の更新も、同じ要求の再送もない
	requests := server.RequestLines()
	updates := slices.DeleteFunc(slices.Clone(requests), func(line string) bool { return line == "GET /repos/owner/repo" })
	if !slices.Equal(updates, []string{"PATCH /repos/owner/repo"}) {
		t.Errorf("got requests %v, want the update without effect to be the only request other than reads of the repository", requests)
	}
	got := decodeResult(t, &stdout)
	if got.Status != "not_completed" {
		t.Errorf("got status %q, want not_completed", got.Status)
	}
	if len(got.Repositories) != 1 || len(got.Repositories[0].LogicalChanges) != 2 {
		t.Fatalf("got repositories %+v, want one repository with two logical changes", got.Repositories)
	}
	mismatched, following := got.Repositories[0].LogicalChanges[0], got.Repositories[0].LogicalChanges[1]
	if mismatched.Result != "failed" || mismatched.Reason != "desired_state_mismatched" {
		t.Errorf("got logical change %+v whose update had no effect, want failed, desired_state_mismatched", mismatched)
	}
	if following.Result != "not_attempted" || following.Reason != "preceding_change_not_completed" {
		t.Errorf("got logical change %+v after the mismatched one, want not_attempted, preceding_change_not_completed", following)
	}
}
