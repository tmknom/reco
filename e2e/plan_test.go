package e2e

import (
	"bytes"
	"context"
	"maps"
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

//trace:checks FR-005 FR-006
func TestPlan_JSON_DistinguishesMatchMismatchAndNotApplicable(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = true
		s.HasProjects = true
		s.AllowSquashMerge = false
		s.AllowMergeCommit = true
		s.AllowRebaseMerge = false
	})
	server := githubtest.NewServer(t, fake)
	// 一致する設定、適用できる不一致、有効なマージ方式が残らないため適用できない不一致を、一つずつ宣言する
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
      has_projects: false
      allow_merge_commit: false
`)
	var stdout bytes.Buffer
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"plan", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1 for a plan with a change that is not applicable", code)
	}
	got := decodeResult(t, &stdout)
	if got.Status != "not_applicable" {
		t.Errorf("got status %q, want not_applicable", got.Status)
	}
	if len(got.Repositories) != 1 {
		t.Fatalf("got repositories %+v, want one repository", got.Repositories)
	}
	applicability := map[string]string{}
	for _, change := range got.Repositories[0].Changes {
		applicability[change.Key] = change.Applicability.State
	}
	// 一致した設定は、変更予定に現れない
	want := map[string]string{
		"general.has_projects":       "applicable",
		"general.allow_merge_commit": "not_applicable",
	}
	if !maps.Equal(applicability, want) {
		t.Errorf("got applicability of planned changes %v, want %v", applicability, want)
	}
}
