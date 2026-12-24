package e2e

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/tmknom/reco/cmd"
	"github.com/tmknom/reco/internal/githubtest"
)

//trace:checks FR-009 INV-003
func TestApply_ApprovalDeclined_LeavesRepositoryUnchanged(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
`)
	before := repo.State()
	var stdout bytes.Buffer
	env := environment(t, workDir, strings.NewReader("n\n"))
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if got := repo.State(); got != before {
		t.Errorf("got state %+v after apply, want it unchanged from %+v", got, before)
	}
	for _, line := range server.RequestLines() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("got request %s, want only reads", line)
		}
	}
	got := decodeResult(t, &stdout)
	if got.Status != "not_approved" || got.Approval.Reason != "declined" {
		t.Errorf("got status %q and approval %+v, want not_approved, declined", got.Status, got.Approval)
	}
}

//trace:checks FR-009 INV-003
func TestApply_StdinNotTerminal_DoesNotUpdateEvenIfApprovalIsGiven(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
`)
	before := repo.State()
	const approval = "y\n"
	stdin := strings.NewReader(approval)
	var stdout bytes.Buffer
	env := environment(t, workDir, stdin)
	env.Stdout = &stdout
	env.StdinIsTerminal = false

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	if got := repo.State(); got != before {
		t.Errorf("got state %+v after apply, want it unchanged from %+v", got, before)
	}
	for _, line := range server.RequestLines() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("got request %s, want only reads", line)
		}
	}
	if unread := stdin.Len(); unread != len(approval) {
		t.Errorf("got %d unread bytes of standard input, want all %d bytes left unread", unread, len(approval))
	}
	got := decodeResult(t, &stdout)
	if got.Status != "not_approved" || got.Approval.Reason != "terminal_unavailable" {
		t.Errorf("got status %q and approval %+v, want not_approved, terminal_unavailable", got.Status, got.Approval)
	}
}

// respondingStdin は、初めて読まれたときに beforeResponse を呼んでから response を返す標準入力。
// 対話承認は承認を待つあいだに標準入力を読むため、そのあいだに起きる出来事を表すのに使う。
type respondingStdin struct {
	beforeResponse func()
	response       io.Reader
	responded      bool
}

func (s *respondingStdin) Read(p []byte) (int, error) {
	if !s.responded {
		s.responded = true
		s.beforeResponse()
	}
	return s.response.Read(p)
}

//trace:checks FR-010 INV-004
func TestApply_ValueChangedByAnotherActorWhileAwaitingApproval_DoesNotStartTheUpdate(t *testing.T) {
	fake := githubtest.NewFake(t)
	repo := fake.AddPublicRepository("owner", "repo")
	repo.Change(func(s *githubtest.RepositoryState) {
		s.DeleteBranchOnMerge = false
	})
	server := githubtest.NewServer(t, fake)
	workDir := writeDeclaration(t, `repositories:
  - name: owner/repo
    general:
      delete_branch_on_merge: true
`)
	stdin := &respondingStdin{
		beforeResponse: func() {
			repo.Change(func(s *githubtest.RepositoryState) {
				s.DeleteBranchOnMerge = true
			})
		},
		response: strings.NewReader("y\n"),
	}
	var stdout bytes.Buffer
	env := environment(t, workDir, stdin)
	env.Stdout = &stdout

	code := cmd.ExecuteWith(context.Background(), []string{"apply", "--format", "json"}, env, dependencies(server))

	if code != 1 {
		t.Errorf("got exit code %d, want 1", code)
	}
	// ほかの主体が変えた値は期待値と同じため、更新を始めなかったことは、状態ではなく要求で確かめる
	for _, line := range server.RequestLines() {
		if !strings.HasPrefix(line, "GET ") {
			t.Errorf("got request %s, want only reads", line)
		}
	}
	got := decodeResult(t, &stdout)
	if got.Status != "not_completed" || got.Approval.Result != "approved" {
		t.Errorf("got status %q and approval result %q, want not_completed after the approval", got.Status, got.Approval.Result)
	}
	if len(got.Repositories) != 1 || len(got.Repositories[0].LogicalChanges) != 1 {
		t.Fatalf("got repositories %+v, want one repository with one logical change", got.Repositories)
	}
	if change := got.Repositories[0].LogicalChanges[0]; change.Result != "not_attempted" || change.Reason != "current_value_changed" {
		t.Errorf("got logical change %+v, want not_attempted for current_value_changed", change)
	}
}
