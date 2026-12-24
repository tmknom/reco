package e2e

import (
	"bytes"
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

//trace:checks FR-008 INV-002
func TestApply_SecondRepositoryNotApplicable_UpdatesNoRepository(t *testing.T) {
	fake := githubtest.NewFake(t)
	first := fake.AddPublicRepository("owner", "first")
	first.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	second := fake.AddPublicRepository("owner", "second")
	second.Change(func(s *githubtest.RepositoryState) {
		s.AllowSquashMerge = true
		s.AllowMergeCommit = true
		s.AllowRebaseMerge = false
	})
	server := githubtest.NewServer(t, fake)
	// 二つ目の宣言は、有効なマージ方式が残らないため適用できない
	workDir := writeDeclaration(t, `repositories:
  - name: owner/first
    general:
      delete_branch_on_merge: true
  - name: owner/second
    general:
      allow_squash_merge: false
      allow_merge_commit: false
`)
	firstBefore, secondBefore := first.State(), second.State()
	var stdout bytes.Buffer
	// 承認が得られる実行でも更新しないことを確かめるため、自動承認を選ぶ
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if got := first.State(); got != firstBefore {
		t.Errorf("got state %+v of the first repository after apply, want it unchanged from %+v", got, firstBefore)
	}
	if got := second.State(); got != secondBefore {
		t.Errorf("got state %+v of the second repository after apply, want it unchanged from %+v", got, secondBefore)
	}
	for _, line := range server.RequestLines() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("got request %s, want only reads", line)
		}
	}
	// 一つ目の宣言は適用できるため、適用不能の結果は、二つ目まで検証を終えたことも示す
	if got := decodeResult(t, &stdout); got.Status != "not_applicable" {
		t.Errorf("got status %q, want not_applicable", got.Status)
	}
}

//trace:checks INV-001
func TestApply_Approved_ChangesOnlyDeclaredSettings(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	// 宣言しない項目は、更新要求が省いた項目を GitHub の既定に戻す誤りを検出できるよう、登録した直後と違う値にする
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
		s.HasIssues = false
		s.HasProjects = false
		s.WebCommitSignoffRequired = true
		s.AllowSquashMerge = false
		s.AllowMergeCommit = true
		s.AllowRebaseMerge = true
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      allow_rebase_merge: false
`)
	want := repo.State()
	want.DeleteBranchOnMerge = true
	want.AllowRebaseMerge = false

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve"}, environment(t, workDir, unreadStdin{t}), dependencies(server))

	if code != 0 {
		t.Errorf("got exit code %d, want 0", code)
	}
	if got := repo.State(); got != want {
		t.Errorf("got state %+v after apply, want %+v with only the declared settings changed", got, want)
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
