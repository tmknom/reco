package e2e

import (
	"bytes"
	"context"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-001 INV-002
func TestApply_InvalidDeclaration_FailsWithoutSendingAnyRequest(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	server := githubtest.NewServer(t, fake)
	// 真偽値を文字列で書いた宣言は、入力不正である
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: "true"
`)
	var stdout bytes.Buffer
	env := environment(t, workDir, unreadStdin{t})
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--auto-approve", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if requests := server.RequestLines(); len(requests) != 0 {
		t.Errorf("got requests %v, want none", requests)
	}
	got := decodeResult(t, &stdout)
	if got.Status != "errored" || got.Error.Code != "invalid_input" {
		t.Errorf("got status %q and error code %q, want errored and invalid_input", got.Status, got.Error.Code)
	}
}
